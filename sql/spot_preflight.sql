-- Read-only. Run against the existing schema before applying sql/init.sql.
-- Resolve duplicate client IDs before adding ui_internal_client.
select member_id, client_id, count(*) as orders
from exchange."order"
where not is_simulation and instrument_type in ('spot','perpetual') and client_id > 0
group by member_id, client_id
having count(*) > 1;

-- Legacy balances are shared by account. A frozen account total is not
-- sufficient evidence to release any individual order. Check the ledger
-- and outstanding messages before deciding how to migrate these orders.
select o.order_id, o.member_id, o.symbol, o.account_id, o.order_side, o.status,
       o.base_amount, o.remain_amount, o.quote_amount, o.turnover, o.fee,
       a.type, a.asset, a.is_simulation, a.frozen as account_frozen,
       d.filled, d.turnover as detail_turnover, d.fees as detail_fees
from exchange."order" o
left join accounts.account a on a.id = o.account_id and a.member_id = o.member_id
left join lateral (
    select coalesce(sum(amount), 0) as filled, coalesce(sum(turnover), 0) as turnover,
           coalesce(sum(fee), 0) as fees
    from exchange.trade_detail where order_id = o.order_id
) d on true
where not o.is_simulation and o.instrument_type in ('spot','perpetual')
  and o.status in ('new','partial') and (to_jsonb(o)->>'fee_rate') is null
order by o.account_id, o.id;

-- The original perpetual path could post to a spot account. Never infer
-- contract ownership or transfer that balance automatically.
select p.account_id,p.symbol,p.position_side,p.margin_mode,p.amount,p.margin,
       a.member_id,a.type,a.asset,a.is_simulation,i.settle_asset
from exchange.position p
left join accounts.account a on a.id=p.account_id
left join exchange.instrument i on i.symbol=p.symbol
where p.amount<>0 and (a.id is null or a.is_simulation or a.type<>'contract'
    or a.asset is distinct from i.settle_asset or i.type is distinct from 'perpetual'
    or p.margin_mode is null or p.margin_mode not in ('isolated','cross')
    or p.leverage<=0 or p.margin<0 or p.entry_price<=0
    or (p.position_side='short')<>(p.amount<0));

select symbol,sum(amount) as signed_open_interest
from exchange.position group by symbol having sum(amount)<>0;

select a.id,a.member_id,a.asset,a.margin,coalesce(sum(p.margin),0) as position_margin
from accounts.account a left join exchange.position p on p.account_id=a.id
where a.type='contract' and not a.is_simulation
group by a.id having a.margin<>coalesce(sum(p.margin),0);
