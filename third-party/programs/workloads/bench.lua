-- Fixed work whose results are printed: arithmetic, formatting, strings,
-- tables, closures and coroutines.
local out = {}
local function emit(...) io.write(string.format(...), "\n") end

local function fib(n) if n < 2 then return n end return fib(n-1) + fib(n-2) end
emit("fib %d", fib(24))

local t, x = {}, 12345
for i = 1, 20000 do x = (x * 1103515245 + 12345) % 2147483648; t[i] = x % 100000 end
table.sort(t)
emit("sorted %d %d %d", t[1], t[10000], t[#t])

local words = {}
for w in string.gmatch(string.rep("the quick brown fox jumps over the lazy dog ", 500), "%a+") do
  words[w] = (words[w] or 0) + 1
end
emit("the %d fox %d", words.the, words.fox)
emit("%s", (string.gsub("abc abc abc", "(%a)(%a)(%a)", "%3%2%1")))

for _, v in ipairs{0, 1, -1.5, 1/3, 2/3, 1e300, -1e-300, 1e100, 100.0, 2^53, math.pi, math.huge, -math.huge} do
  emit("%.17g %.6f %e %g %a %s", v, v, v, v, v, tostring(v))
end
for i = 1, 30 do
  local v = i * 0.7
  emit("%.14g %.14g %.14g %.14g %.14g %.14g", math.sin(v), math.exp(v), math.log(v), math.sqrt(v), v ^ 2.5, math.fmod(v, 1.3))
end
emit("%d %d %d", math.maxinteger, math.mininteger, 123456789 * 987654321)
emit("%s %s %s", tostring(tonumber("0x1p4")), tostring(tonumber("  3.14  ")), tostring(tonumber("1e5")))

local gen = coroutine.wrap(function() for i = 1, 100 do coroutine.yield(i * i) end end)
local sum = 0
for _ = 1, 100 do sum = sum + gen() end
emit("coroutines %d", sum)
emit("%q", "a\0b\n\"c\"\\")
emit("%s", os.date("!%Y-%m-%d %H:%M:%S %j %a %b", 1234567890))
