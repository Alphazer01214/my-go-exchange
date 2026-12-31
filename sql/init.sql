create schema if not exists members;
create schema if not exists exchange;
create schema if not exists accounts;
create schema if not exists otc;
create schema if not exists blockchain;

-- members
create table if not exists members.member(
    id bigserial primary key,
    username varchar(128) not null,
    email varchar(128) not null,
    phone varchar(32) not null,
    password_hash varchar(256) not null,
    public_orders boolean not null default false,

    country varchar(64),
    real_name varchar(64),
    identity_card varchar(128),
    avatar varchar(255),

    created_at bigint not null default 0,
    updated_at bigint not null default 0,
    last_login_at bigint not null default 0
);

create unique index if not exists
    ui_member_email on members.member (lower(email)) where email <> '';
create unique index if not exists
    ui_member_phone on members.member (phone) where phone <> '';
create unique index if not exists
    ui_member_username on members.member (username) where username <> '';

create table if not exists members.member_login_log(
    id bigserial primary key,
    member_id bigint not null,
    ip varchar(45),
    user_agent varchar(255),

    timestamp bigint not null default 0
);
create table if not exists members.refresh_session(
    digest varchar(64) primary key,
    member_id bigint not null references members.member(id),
    expires_at bigint not null
);
create index if not exists
    idx_member_login_log on members.member_login_log (member_id);


-- accounts
create table if not exists accounts.account (
    id bigserial primary key,
    member_id bigint not null,

    type varchar(32) not null,
    asset varchar(64) not null,
    is_simulation boolean not null default false,

    balance numeric(38,18) not null default 0,
    available numeric(38,18) not null default 0,
    frozen numeric(38,18) not null default 0,
    margin numeric(38,18) not null default 0,

    enable boolean not null default true,

    created_at bigint not null default 0,
    updated_at bigint not null default 0,

    constraint account_type_valid
        check (type in ('spot', 'contract')),

    constraint account_balance_non_negative
        check (balance >= 0),

    constraint account_available_non_negative
        check (available >= 0),

    constraint account_frozen_non_negative
        check (frozen >= 0),

    constraint account_margin_non_negative
        check (margin >= 0),

    constraint account_balance_consistent
        check (balance = available + frozen + margin)
);

create unique index if not exists ui_account_identity
    on accounts.account (
        member_id,
        is_simulation,
        type,
        asset
    );

create table if not exists accounts.transaction(
    id bigserial primary key,
    member_id bigint not null,
    account_id bigint not null,
    asset varchar(64) not null,
    tx_type varchar(16) not null,
    balance numeric(38,18) not null default 0,
    message text,
    status varchar(16) not null default 'completed',

    amount numeric(38,18) not null default 0,
    fee numeric(38,18) not null default 0,
    remark varchar(256),

    created_at bigint not null default 0
);
-- 时间降序索引
create index if not exists
    idx_transaction_member on accounts.transaction (member_id, created_at desc);


-- exchange
create table if not exists exchange.asset(
    id bigserial primary key,
    name varchar(128),
    symbol varchar(64) not null,
    type varchar(16),

--     decimals int not null default 8,
    step numeric(38,18),
    created_at bigint,
    updated_at bigint,
    enabled boolean not null default true
    );
create unique index if not exists
    ui_asset_symbol on exchange.asset (symbol);

insert into exchange.asset (name, symbol, step, enabled)
values
    ('Bitcoin', 'BTC', 0.001, true),
    ('USDT', 'USDT', 0.001, true)
on conflict (symbol) do nothing;

create table if not exists exchange.instrument(
    symbol varchar(32) primary key,
    type varchar(32),
    base_asset varchar(32),
    quote_asset varchar(32),
    settle_asset varchar(32),
    base_step numeric(38,18),
    quote_step numeric(38,18),
    price_tick numeric(38,18),
    amount_step numeric(38,18),
    min_volume numeric(38,18),
    max_volume numeric(38,18),
    funding_fee_rate numeric(38,18),
    maker_fee_rate numeric(38,18),
    taker_fee_rate numeric(38,18),
    buy_fee_rate numeric(38,18) default 0,
    sell_fee_rate numeric(38,18) default 0,
    max_leverage numeric(38,18),
    contract_multiplier numeric(38,18),
    funding_interval int,
    maintenance_margin_rate numeric(38,18),

    enable boolean default true,
    enable_exchange boolean default true,
    enable_market_buy boolean default true,
    enable_market_sell boolean default true,

    created_at bigint,
    updated_at bigint,

    check (type in ('spot', 'perpetual')),

    foreign key (base_asset) references exchange.asset(symbol),
    foreign key (quote_asset) references exchange.asset(symbol),
    foreign key (settle_asset) references exchange.asset(symbol)
);

-- 兼容已存在的库
alter table exchange.instrument
    add column if not exists buy_fee_rate numeric(38,18) default 0;
alter table exchange.instrument
    add column if not exists sell_fee_rate numeric(38,18) default 0;
do $$
begin
    if exists (
        select 1 from information_schema.columns
        where table_schema = 'exchange' and table_name = 'instrument' and column_name = 'contract_multipler'
    ) then
        alter table exchange.instrument rename column contract_multipler to contract_multiplier;
    end if;
end $$;

insert into exchange.instrument (
                                 symbol, type, base_asset, quote_asset,settle_asset, base_step, quote_step, price_tick, amount_step, min_volume, max_volume, funding_fee_rate, maker_fee_rate, taker_fee_rate, buy_fee_rate, sell_fee_rate, max_leverage, contract_multiplier, funding_interval, maintenance_margin_rate, enable, enable_exchange, enable_market_buy, enable_market_sell, created_at, updated_at
)
values
    ('BTCUSDT', 'perpetual', 'BTC', 'USDT', 'USDT', 0.0001, 0.01, 0.01, 0.0001, 0.0001, 100, 0.0001, 0.0001, 0.0001, 0.0001, 0.0001, 100, 1, 3600, 0.005, true, true, true, true, extract(epoch from now()), extract(epoch from now())),
    ('BTC/USDT', 'spot', 'BTC', 'USDT', 'USDT', 0.0001, 0.01, 0.01, 0.0001, 0.0001, 100, 0.0001, 0.0001, 0.0001, 0.0001, 0.0001, 100, 1, 3600, 0.005, true, true, true, true, extract(epoch from now()), extract(epoch from now()))
on conflict (symbol) do nothing;



create table if not exists exchange.trading_pair(
    symbol varchar(32) primary key,
    base_asset varchar(32),
    quote_asset varchar(32),

    base_step numeric(38,18),
    quote_step numeric(38,18),
    price_step numeric(38,18),

    price_tick numeric(38,18),
    amount_step numeric(38,18),
    min_turnover numeric(38,18),
    min_volume numeric(38,18),
    max_volume numeric(38,18),

    enable boolean default true,
    enable_exchange boolean default true,
    enable_market_buy boolean default true,
    enable_market_sell boolean default true,

    created_at bigint,
    updated_at bigint,

    check (base_asset <> quote_asset),
    check (base_step > 0),
    check (quote_step > 0),
    check (price_step > 0)
);

create table if not exists exchange.order(
    is_simulation boolean not null default false,
    simulation_fee_rate numeric(38,18) not null default 0,
    id bigserial primary key,
    order_id varchar(64) not null,
    member_id bigint not null,
    account_id bigint not null,
    client_id bigint not null default 0,

    symbol varchar(64) not null,
    instrument_type varchar(32),
    order_type varchar(16),
    order_side varchar(16),
    position_side varchar(16),
    position_margin_mode varchar(16),

    margin numeric(38,18) not null default 0,
    price numeric(38,18) not null default 0,
    base_amount numeric(38,18) not null default 0,
    quote_amount numeric(38,18) not null default 0,
    remain_amount numeric(38,18) not null default 0,
    turnover numeric(38,18) not null default 0,
    fee numeric(38,18) not null default 0,
    leverage numeric(38,18) not null default 1,

    status varchar(16) not null default 'new',
    created_at bigint not null default 0,
    updated_at bigint not null default 0,
    completed_at bigint not null default 0,
    cancelled_at bigint not null default 0,
    expired_at bigint not null default 0
);
create unique index if not exists
    ui_order_order_id on exchange.order (order_id);
create index if not exists
    idx_order_member_status on exchange.order (member_id, status);

create table if not exists exchange.position(
    id bigserial primary key,
    position_id varchar(64) not null,
    account_id bigint not null,
    symbol varchar(64) not null,
    position_side varchar(16) not null,
    margin_mode varchar(16),

    amount numeric(38,18) not null default 0,
    entry_price numeric(38,18) not null default 0,
    mark_price numeric(38,18) not null default 0,
    liquidation_price numeric(38,18) not null default 0,
    leverage numeric(38,18) not null default 1,
    margin numeric(38,18) not null default 0,
    unrealized_pnl numeric(38,18) not null default 0,
    realized_pnl numeric(38,18) not null default 0,

    created_at bigint not null default 0,
    updated_at bigint not null default 0
);
create unique index if not exists
    ui_position_id on exchange.position (position_id);
create unique index if not exists
    ui_position_account_symbol_side on exchange.position (account_id, symbol, position_side);

create table if not exists exchange.trade_detail(
    trade_id varchar(64) not null,
    order_id varchar(64) not null,
    symbol varchar(64) not null,
    order_side varchar(16),

    price numeric(38,18) not null default 0,
    amount numeric(38,18) not null default 0,
    turnover numeric(38,18) not null default 0,
    fee numeric(38,18) not null default 0,
    "timestamp" bigint not null default 0,

    primary key (trade_id, order_id)
);
create index if not exists
    idx_trade_detail_order on exchange.trade_detail (order_id);

-- Additive upgrades for existing installations of this project.
alter table members.member add column if not exists public_orders boolean not null default false;
alter table accounts.transaction
    add column if not exists balance numeric(38,18) not null default 0,
    add column if not exists message text,
    add column if not exists status varchar(16) not null default 'completed';
alter table exchange."order"
    add column if not exists is_simulation boolean not null default false,
    add column if not exists simulation_fee_rate numeric(38,18) not null default 0,
    add column if not exists fee_rate numeric(38,18),
    add column if not exists cancel_remain_amount numeric(38,18);
-- Do not backfill legacy fee rates: those orders did not reserve fees.
create unique index if not exists ui_simulation_grant on accounts.transaction(member_id)
    where tx_type = 'simulation_init';
create unique index if not exists ui_simulation_client on exchange."order"(member_id,client_id)
    where is_simulation and client_id > 0;
create table if not exists exchange.order_outbox (
    id bigserial primary key,
    order_id varchar(64) not null references exchange."order"(order_id),
    topic varchar(32) not null,
    unique(order_id,topic)
);

-- Development market definitions. Enabling internal routing is a separate opt-in.
insert into exchange.asset (name,symbol,step,enabled)
values ('Ethereum','ETH',0.0001,true),('Solana','SOL',0.001,true)
on conflict (symbol) do nothing;

insert into exchange.instrument
(symbol,type,base_asset,quote_asset,settle_asset,base_step,quote_step,price_tick,amount_step,
 min_volume,max_volume,buy_fee_rate,sell_fee_rate,enable,enable_exchange,
 enable_market_buy,enable_market_sell,created_at,updated_at)
select pair,'spot',asset,'USDT','USDT',lot,0.01,0.01,lot,lot,maximum,0.001,0.001,
       true,true,false,false,(extract(epoch from now())*1000)::bigint,(extract(epoch from now())*1000)::bigint
from (values ('ETH/USDT','ETH',0.0001,100),('SOL/USDT','SOL',0.001,1000)) as rules(pair,asset,lot,maximum)
on conflict (symbol) do nothing;

-- USDT linear perpetual risk state. Epochs are UTC milliseconds.
alter table exchange.instrument
    add column if not exists mark_price numeric(38,18) not null default 0,
    add column if not exists mark_at bigint not null default 0,
    add column if not exists last_funding_at bigint not null default 0;
alter table exchange.position add column if not exists liquidating boolean not null default false;
alter table accounts.account add column if not exists deficit numeric(38,18) not null default 0 check(deficit >= 0);
create unique index if not exists ui_internal_client on exchange."order"(member_id,client_id)
    where not is_simulation and instrument_type in ('spot','perpetual') and client_id > 0;
create index if not exists idx_active_contract on exchange."order"(account_id, symbol, position_side)
    where instrument_type='perpetual' and status in ('new','partial');
create unique index if not exists ui_funding_period on accounts.transaction(account_id,message)
    where tx_type='funding';

-- Internal markets.
create index if not exists idx_internal_open_member on exchange."order"(member_id) where status in ('new','partial');
insert into exchange.instrument (
                                 symbol, type, base_asset, quote_asset,settle_asset, base_step, quote_step, price_tick, amount_step, min_volume, max_volume, funding_fee_rate, maker_fee_rate, taker_fee_rate, buy_fee_rate, sell_fee_rate, max_leverage, contract_multiplier, funding_interval, maintenance_margin_rate, enable, enable_exchange, enable_market_buy, enable_market_sell, created_at, updated_at
)
values
    ('ETHUSDT', 'perpetual', 'ETH', 'USDT', 'USDT', 0.0001, 0.01, 0.01, 0.0001, 0.0001, 100, 0.0001, 0.0001, 0.0001, 0.0001, 0.0001, 100, 1, 3600, 0.005, true, true, true, true, extract(epoch from now()), extract(epoch from now()))
on conflict (symbol) do nothing;

-- Manual funding. No privileges or balances are granted by this migration.
do $$
begin
    if not exists (select 1 from pg_constraint where conrelid='accounts.account'::regclass
                   and conname='account_type_valid' and pg_get_constraintdef(oid) like '%funding%') then
        alter table accounts.account drop constraint if exists account_type_valid;
        alter table accounts.account add constraint account_type_valid
            check (type in ('spot','contract') or (type='funding' and not is_simulation));
    end if;
end $$;

create schema if not exists exchange_admin;
-- Only move a previous installation owned by this project and linked to its funding table.
do $$
begin
    if to_regclass('exchange_admin.admin') is null and exists (
        select 1 from pg_constraint fk
        join pg_class a on a.oid=fk.confrelid
        join pg_namespace n on n.oid=a.relnamespace
        join pg_class l on l.relnamespace=n.oid and l.relname='operation_log'
        where fk.conrelid=to_regclass('accounts.fund_request') and fk.contype='f'
          and n.nspname='admin' and a.relname='admin'
          and a.relowner=current_user::regrole and l.relowner=a.relowner
          and exists (select 1 from pg_constraint where conrelid=l.oid and confrelid=fk.conrelid)
    ) then
        alter table admin.admin set schema exchange_admin;
        alter table admin.operation_log set schema exchange_admin;
    end if;
end $$;
create table if not exists exchange_admin.admin (
    id bigserial primary key,
    username varchar(64) not null unique,
    password_hash text not null,
    enabled boolean not null default true
);

alter table exchange_admin.admin add column if not exists session_hash text not null default '';

-- A member's client ID identifies exactly one instruction, including its direction.
create table if not exists accounts.fund_request (
    id bigserial primary key,
    member_id bigint not null references members.member(id),
    account_id bigint not null references accounts.account(id),
    client_id varchar(64) not null,
    kind varchar(16) not null check (kind in ('deposit','withdraw')),
    asset varchar(64) not null,
    amount numeric(38,18) not null check (amount > 0),
    address varchar(256) not null default '',
    status varchar(16) not null default 'pending',
    created_at bigint not null,
    reviewed_at bigint,
    reviewer_id bigint references exchange_admin.admin(id),
    reason varchar(256) not null default '',
    unique(member_id,client_id),
    check ((kind='deposit' and address='') or (kind='withdraw' and length(trim(address))>0))
);
do $$
declare old_check name;
begin
    if not exists (select 1 from pg_constraint where conrelid='accounts.fund_request'::regclass and conname='fund_review_state') then
        for old_check in select conname from pg_constraint where conrelid='accounts.fund_request'::regclass
            and contype='c' and pg_get_constraintdef(oid) like '%reviewer_id%' and pg_get_constraintdef(oid) like '%pending%'
        loop
            execute format('alter table accounts.fund_request drop constraint %I', old_check);
        end loop;
        alter table accounts.fund_request add constraint fund_review_state check (
            (status='pending' and reviewer_id is null and reviewed_at is null and reason='')
            or (status='cancelled' and kind='withdraw' and reviewer_id is null and reviewed_at is not null and reason='')
            or (status in ('completed','rejected') and reviewer_id is not null and reviewed_at is not null
                and (status='completed' or length(trim(reason))>0)));
    end if;
end $$;
create index if not exists idx_fund_request_queue on accounts.fund_request(kind,status,id desc);
create index if not exists idx_fund_request_owner on accounts.fund_request(member_id,kind,id desc);

create table if not exists exchange_admin.operation_log (
    id bigserial primary key,
    admin_id bigint not null references exchange_admin.admin(id),
    action varchar(64) not null,
    request_id bigint references accounts.fund_request(id),
    reason varchar(256) not null default '',
    created_at bigint not null
);
create unique index if not exists ui_fund_review on exchange_admin.operation_log(request_id)
    where action in ('fund.approve','fund.reject');

-- Agreement versions are null for legacy and system-provisioned accounts.
create table if not exists accounts.account_opening (
    member_id bigint not null references members.member(id),
    account_type varchar(32) not null check (account_type in ('funding','spot','contract')),
    status varchar(16) not null check (status in ('opened','disabled')),
    agreement_version varchar(64),
    opened_at bigint not null,
    updated_at bigint not null,
    primary key(member_id,account_type)
);

-- Backfill only members who already had internal accounts. Never infer
-- consent from a simulation grant or change an existing account's state.
with existing as (
    select a.member_id, bool_or(a.type='contract') has_contract,
           bool_or(a.enable) active, min(nullif(a.created_at,0)) first_at
    from accounts.account a join members.member m on m.id=a.member_id
    where not a.is_simulation
    group by a.member_id
)
insert into accounts.account_opening(member_id,account_type,status,opened_at,updated_at)
select e.member_id, k.kind,
       case when coalesce(bool_or(a.enable),e.active) then 'opened' else 'disabled' end,
       coalesce(min(nullif(a.created_at,0)),e.first_at,0), (extract(epoch from now())*1000)::bigint
from existing e cross join (values ('funding'),('spot'),('contract')) k(kind)
left join accounts.account a on a.member_id=e.member_id and a.type=k.kind and not a.is_simulation
where k.kind<>'contract' or e.has_contract
group by e.member_id,k.kind,e.first_at,e.active
on conflict (member_id,account_type) do nothing;

insert into accounts.account(member_id,type,asset,is_simulation,created_at,updated_at)
select o.member_id,o.account_type,a.symbol,false,
       (extract(epoch from now())*1000)::bigint,(extract(epoch from now())*1000)::bigint
from accounts.account_opening o cross join exchange.asset a
where o.status='opened' and a.enabled and (o.account_type<>'contract' or a.symbol='USDT')
on conflict (member_id,is_simulation,type,asset) do nothing;

create table if not exists accounts.transfer (
    id bigserial primary key,
    member_id bigint not null references members.member(id),
    client_id varchar(64) not null,
    from_account_id bigint not null references accounts.account(id),
    to_account_id bigint not null references accounts.account(id),
    from_type varchar(32) not null check (from_type in ('funding','spot','contract')),
    to_type varchar(32) not null check (to_type in ('funding','spot','contract')),
    asset varchar(64) not null,
    amount numeric(38,18) not null check (amount > 0),
    from_available numeric(38,18) not null check (from_available >= 0),
    to_available numeric(38,18) not null check (to_available >= 0),
    status varchar(16) not null check (status='completed'),
    created_at bigint not null,
    unique(member_id,client_id),
    check(from_account_id<>to_account_id and from_type<>to_type),
    check(asset='USDT' or (from_type<>'contract' and to_type<>'contract'))
);
create index if not exists idx_transfer_member on accounts.transfer(member_id,id desc);
create unique index if not exists ui_transfer_leg on accounts.transaction(account_id,message)
    where tx_type in ('transfer_in','transfer_out');
