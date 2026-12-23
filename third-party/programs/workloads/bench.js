// Fixed work whose results are printed.
function fib(n) { return n < 2 ? n : fib(n - 1) + fib(n - 2); }
print("fib " + fib(21));
var a = [], x = 12345;
for (var i = 0; i < 5000; ++i) { x = (x * 1103 + 12345) % 2147483647; a.push(x % 100000); }
a.sort(function (p, q) { return p - q; });
print("sorted " + a[0] + " " + a[2500] + " " + a[4999]);
var s = new Array(301).join("the quick brown fox jumps over the lazy dog ");
print(s.match(/o\w/g).length + " " + s.replace(/(\w+) (\w+)/g, "$2 $1").slice(0, 80));
print(JSON.stringify(JSON.parse('{"a":[1,2.5,null,true,"\\u00e9"],"b":{"c":-0.5e3}}'), null, 2));
var values = [0, 1, -1.5, 1 / 3, 2 / 3, 1e21, 1e-7, 123456789.125, Math.PI, 1 / 0, -1 / 0, 0 / 0, 5e-324, 1.7976931348623157e308];
values.forEach(function (v) {
	print([String(v), isFinite(v) ? v.toFixed(5) : "-", isFinite(v) ? v.toExponential(6) : "-",
		isFinite(v) ? v.toPrecision(12) : "-", v.toString(16)].join(" "));
});
for (var k = 1; k <= 30; ++k) {
	var v = k * 0.7;
	print([Math.sin(v), Math.exp(v), Math.log(v), Math.sqrt(v), Math.pow(v, 2.5), Math.atan2(v, 3), v % 1.3, Math.floor(-v), Math.round(-v)].join(" "));
}
print(parseInt("123abc") + " " + parseFloat("3.25e2x") + " " + (0xffffffff | 0) + " " + (-1 >>> 0));
print(new Date(Date.UTC(2024, 1, 29, 12, 30, 15)).toISOString());
var counter = (function () { var c = 0; return function () { return ++c; }; })();
for (var j = 0; j < 100000; ++j) counter();
print("counter " + counter());
var o = {}; for (var m = 0; m < 3000; ++m) o["k" + (m * 7 % 1000)] = m;
print(Object.keys(o).length + " " + Object.keys(o).slice(0, 8).join(","));
try { null.f(); } catch (e) { print(e.name + ": " + e.message); }
