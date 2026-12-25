-- Existing orders did not reserve fees. Keep their snapshot at zero.
alter table exchange."order"
    add column if not exists is_simulation boolean not null default false,
    add column if not exists simulation_fee_rate numeric(38,18) not null default 0;
