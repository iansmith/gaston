.bail off
.mode list
CREATE TABLE item(id INTEGER PRIMARY KEY, name TEXT NOT NULL, price REAL, qty INTEGER, grp TEXT);
WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < 3000)
INSERT INTO item SELECT i, 'item' || i, (i*7919 % 10007) / 97.0, i*31 % 113, char(65 + i % 7) FROM n;
CREATE INDEX item_grp ON item(grp, price);
SELECT grp, count(*), sum(qty), round(avg(price), 6), min(name), max(price), total(price) FROM item GROUP BY grp ORDER BY grp;
SELECT a.id, a.name, b.name FROM item a JOIN item b ON b.id = a.id * 2 WHERE a.price > 100 ORDER BY a.price DESC, a.id LIMIT 10;
SELECT grp, id, rank() OVER (PARTITION BY grp ORDER BY price DESC) AS r, sum(qty) OVER (PARTITION BY grp ORDER BY id) FROM item WHERE id <= 60 ORDER BY grp, r;
BEGIN;
UPDATE item SET price = price * 1.1 WHERE grp = 'C';
DELETE FROM item WHERE qty % 5 = 0;
SELECT count(*), sum(price) FROM item;
ROLLBACK;
SELECT count(*), sum(price) FROM item;
SELECT 1.0/3, 2.0/3, 1e300*10, -1e-300/1e10, 100.0, 9223372036854775807, -9223372036854775808, 9223372036854775807+1;
SELECT CAST('3.14159265358979' AS REAL), CAST('1e22' AS REAL), 0.1+0.2, 123456.789e3, 2.5e-9;
SELECT printf('%.17g %10.4f %-8d| %x %o %,d %s %q', 3.141592653589793, -2.5, 42, 255, 8, 1234567, 'str', 'a''b');
SELECT sqrt(2), pow(2, 0.5), exp(1), ln(10), sin(1), cos(1), atan2(1, 2), floor(-1.5), ceil(-1.5), trunc(-1.5), mod(10, 3);
SELECT upper('abc'), lower('ABC'), length('héllo'), substr('hello', 2, 3), replace('aaa', 'a', 'bb'), trim('  x  '), instr('hello', 'll'), hex(x'00ff'), quote(x'0102'), typeof(1.5), unicode('é');
SELECT date('2000-01-31', '+1 month'), datetime(1234567890, 'unixepoch'), julianday('2024-03-01') - julianday('2024-02-01'), strftime('%Y %j %W', '2024-12-31');
SELECT json_object('a', 1, 'b', json_array(1.5, 'x', NULL)), json_extract('{"a":[1,2,{"b":3}]}', '$.a[2].b'), sum(value) FROM json_each('[1,2,3,4]');
CREATE VIRTUAL TABLE doc USING fts5(body);
INSERT INTO doc SELECT name || ' group ' || grp || CASE WHEN id % 10 = 0 THEN ' special' ELSE '' END FROM item;
SELECT count(*) FROM doc WHERE doc MATCH 'special AND group';
CREATE VIRTUAL TABLE box USING rtree(id, x0, x1, y0, y1);
INSERT INTO box SELECT id, qty, qty+2, price, price+3 FROM item WHERE id <= 500;
SELECT count(*), min(id), max(id) FROM box WHERE x0 >= 10 AND x1 <= 40 AND y0 >= 20 AND y1 <= 80;
SELECT group_concat(id) FROM (SELECT id FROM item ORDER BY price, id LIMIT 20);
PRAGMA integrity_check;
ANALYZE;
SELECT * FROM sqlite_stat1 ORDER BY 1, 2;
EXPLAIN QUERY PLAN SELECT * FROM item WHERE grp = 'B' AND price > 3;
INSERT INTO item(id, name) VALUES(1, 'duplicate');
SELECT nosuch FROM item;
.dump box_node
.schema item
VACUUM;
SELECT count(*) FROM item;
