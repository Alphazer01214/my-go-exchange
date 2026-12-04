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

    country varchar(64),
    real_name varchar(64),
    identity_card varchar(128),
    avatar varchar(255),

    -- 时间戳统一存 Unix 秒，与实体 int64 对应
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
create index if not exists
    idx_member_login_log on members.member_login_log (member_id);


-- accounts
create table if not exists accounts.account(
    id bigserial primary key,
    member_id bigint not null,
--     asset_id bigint not null,
    asset varchar(64) not null,

    balance numeric(38,18) not null default 0,
    available numeric(38,18) not null default 0,
    frozen numeric(38,18) not null default 0,

    created_at bigint not null default 0,
    updated_at bigint not null default 0,

    constraint account_balance_non_negative check (balance >= 0),
    constraint account_available_non_negative check (available >= 0),
    constraint account_frozen_non_negative check (frozen >= 0),
    constraint account_frozen_within_balance check (frozen <= balance)
);
create unique index if not exists
    ui_account_member on accounts.account (member_id, asset);

create table if not exists accounts.transaction(
    id bigserial primary key,
    member_id bigint not null,
    asset varchar(64) not null,
    tx_type varchar(16) not null,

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
    ui_asset_symbol on accounts.asset (symbol);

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
    max_leverage numeric(38,18),
    contract_multipler numeric(38,18),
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
insert into exchange.instrument (
                                 symbol, type, base_asset, quote_asset,settle_asset, base_step, quote_step, price_tick, amount_step, min_volume, max_volume, funding_fee_rate, maker_fee_rate, taker_fee_rate, max_leverage, contract_multipler, funding_interval, maintenance_margin_rate, enable, enable_exchange, enable_market_buy, enable_market_sell, created_at, updated_at
)
values
    ('BTCUSDT', 'perpetual', 'BTC', 'USDT', 'USDT', 0.0001, 0.01, 0.01, 0.0001, 0.0001, 100, 0.0001, 0.0001, 0.0001, 100, 1, 3600, 0.005, true, true, true, true, extract(epoch from now()), extract(epoch from now())),
    ('BTC/USDT', 'spot', 'BTC', 'USDT', 'USDT', 0.0001, 0.01, 0.01, 0.0001, 0.0001, 100, 0.0001, 0.0001, 0.0001, 100, 1, 3600, 0.005, true, true, true, true, extract(epoch from now()), extract(epoch from now()))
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

create table if not exists exchange.exchange_order(
    id bigserial primary key,

    base_asset varchar(32),
    quote_asset varchar(32),


)
