create schema if not exists social;

create table if not exists social.post (
    id bigserial primary key,
    member_id bigint not null references members.member(id),
    symbol text not null,
    title text not null,
    visibility text not null default 'public',
    content text not null,
    status text not null,
    comment_count bigint not null default 0 check (comment_count >= 0),
    like_count bigint not null default 0 check (like_count >= 0),
    view_count bigint not null default 0 check (view_count >= 0),
    favorite_count bigint not null default 0 check (favorite_count >= 0),
    share_count bigint not null default 0 check (share_count >= 0),
    is_pinned boolean not null default false,
    ip text not null,
    created_at bigint not null,
    updated_at bigint not null
);

create table if not exists social.post_like (
    id bigserial primary key,
    member_id bigint not null references members.member(id),
    post_id bigint not null references social.post(id),
    created_at bigint not null,
    unique (member_id, post_id)
);

create table if not exists social.post_favorite (
    id bigserial primary key,
    member_id bigint not null references members.member(id),
    post_id bigint not null references social.post(id),
    created_at bigint not null,
    unique (member_id, post_id)
);

create table if not exists social.comment (
    id bigserial primary key,
    member_id bigint not null references members.member(id),
    post_id bigint not null references social.post(id),
    root_id bigint not null,
    parent_id bigint not null,
    reply_to bigint not null,
    content text not null,
    like_count bigint not null default 0 check (like_count >= 0),
    reply_count bigint not null default 0 check (reply_count >= 0),
    status text not null,
    is_pinned boolean not null default false,
    ip text not null,
    created_at bigint not null,
    updated_at bigint not null
);

create table if not exists social.comment_like (
    id bigserial primary key,
    member_id bigint not null references members.member(id),
    comment_id bigint not null references social.comment(id),
    created_at bigint not null,
    unique (member_id, comment_id)
);

create table if not exists social.notification (
    id bigserial primary key,
    to_member_id bigint not null references members.member(id),
    from_member_id bigint not null references members.member(id),
    content text not null,
    is_read boolean not null default false,
    created_at bigint not null
);

create table if not exists social.chat_message (
    id bigserial primary key,
    from_member_id bigint not null references members.member(id),
    to_member_id bigint not null references members.member(id),
    content text not null,
    is_read boolean not null default false,
    created_at bigint not null
);

create index if not exists post_feed on social.post (is_pinned desc, created_at desc, id desc) where status = 'public';
create index if not exists comment_thread on social.comment (post_id, root_id, created_at, id) where status = 'public';
create index if not exists favorite_member on social.post_favorite (member_id, id desc);
create index if not exists notification_inbox on social.notification (to_member_id, id desc);
create index if not exists chat_pair on social.chat_message (from_member_id, to_member_id, id desc);
