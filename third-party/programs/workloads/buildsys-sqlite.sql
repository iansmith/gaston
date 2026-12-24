-- The run step of cmd/buildsys for SQLite, which has no tests of its own.
-- buildsys-sqlite.out is what the musl-gcc build answers, byte for byte.
-- quote() of a REAL is not asked for: it writes more digits than 17 as long
-- double is wider than double or not, and under gaston -musl it is double.
.headers on
.mode list
create table customer(id integer primary key, name text not null, region text, credit real);
create table item(id integer primary key, title text, price real);
create table sale(id integer primary key, customer integer references customer, item integer references item,
  qty integer, day integer, note text);

begin;
with recursive n(i) as (select 1 union all select i+1 from n where i < 200)
insert into customer select i, printf('customer-%04d', i),
  case i % 5 when 0 then 'north' when 1 then 'south' when 2 then 'east' when 3 then 'west' else null end,
  (i * 7919 % 10000) / 7.0 from n;
with recursive n(i) as (select 1 union all select i+1 from n where i < 50)
insert into item select i, printf('item %c%c', 65 + i % 26, 97 + i % 7), (i * 104729 % 9973) / 100.0 from n;
with recursive n(i) as (select 1 union all select i+1 from n where i < 6000)
insert into sale select i, 1 + i * 37 % 200, 1 + i * 91 % 50, 1 + i % 9, i % 365,
  case when i % 11 = 0 then printf('n%x', i * 2654435761 % 4294967296) end from n;
commit;

create index sale_customer on sale(customer, day);
create index sale_item on sale(item);
create index customer_region on customer(region);
analyze;

select count(*), sum(qty), min(day), max(day), count(note), total(qty * 0.1) from sale;

-- joins and group by
select c.region, count(*) as sales, sum(s.qty) as units, round(sum(s.qty * i.price), 2) as revenue,
  printf('%.6f', avg(i.price)) as avgprice
  from sale s join customer c on c.id = s.customer join item i on i.id = s.item
  group by c.region order by c.region;
select i.id, i.title, count(*) as n, sum(s.qty) as units, round(sum(s.qty) * i.price, 3) as revenue
  from item i left join sale s on s.item = i.id
  group by i.id having units > 500 order by revenue desc, i.id limit 40;
select substr(c.name, -2) as tail, count(distinct s.item) as items, max(s.day) as last
  from customer c join sale s on s.customer = c.id
  where c.region = 'north' group by tail order by tail;

-- window functions
select region, name, spent, rank() over (partition by region order by spent desc) as place,
  printf('%.4f', sum(spent) over (partition by region order by spent desc, name)) as running,
  printf('%.4f', spent / sum(spent) over (partition by region)) as share
  from (select c.region as region, c.name as name, round(sum(s.qty * i.price), 2) as spent
        from sale s join customer c on c.id = s.customer join item i on i.id = s.item
        group by c.id)
  where region is not null
  order by region, place, name limit 60;
select day, sum(qty) as units,
  round(avg(sum(qty)) over (order by day rows between 6 preceding and current row), 5) as week,
  lag(sum(qty), 1, 0) over (order by day) as before
  from sale group by day order by day limit 50;

-- recursive common table expressions
with recursive fib(n, a, b) as (select 1, 0, 1 union all select n+1, b, a+b from fib where n < 80)
select n, a from fib where n % 4 = 0;
with recursive mandel(x, y, a, b, k) as (
  select x, y, 0.0, 0.0, 0 from
    (with recursive v(x) as (select -2.0 union all select x+0.05 from v where x < 0.5) select x from v),
    (with recursive w(y) as (select -1.0 union all select y+0.1 from w where y < 1.0) select y from w)
  union all
  select x, y, a*a - b*b + x, 2.0*a*b + y, k+1 from mandel where a*a + b*b < 4.0 and k < 27)
select group_concat(substr(' .+*#', 1 + min(m/7, 4), 1), '') as picture
  from (select x, y, max(k) as m from mandel group by y, x order by y, x) group by y order by y;

-- REAL to text and back
with recursive n(i) as (select 1 union all select i+1 from n where i < 40)
select i, i / 7.0, round(i / 7.0, 3), printf('%.15g %.10e %8.3f %d', sqrt(i), exp(i / 3.0), -i / 11.0, i * 1000003),
  cast(printf('%.17g', i * 0.1) as real) = i * 0.1 as same from n;
select 1e308 * 10, -1e-320, 9223372036854775807, -9223372036854775807 - 1, 0.1 + 0.2, 1.0 / 3.0,
  typeof(1 / 2), 7 / -2, 7 % -2, cast('  12.5abc' as real), hex(zeroblob(4)), upper('mixed Case');

-- updates in a transaction that is rolled back, then one that is kept
begin;
update sale set qty = qty * 2 where day < 100;
delete from sale where id % 3 = 0;
select count(*), sum(qty) from sale;
rollback;
select count(*), sum(qty) from sale;
begin;
update customer set credit = credit - (select coalesce(sum(qty), 0) from sale where customer = customer.id) / 10.0;
delete from sale where note is not null;
commit;
select count(*), sum(qty), round(sum(credit), 6) from sale, customer where customer.id = sale.customer;
explain query plan select * from sale where customer = 7 and day > 100;
pragma integrity_check;
pragma foreign_key_check;
