# A workload for jq under cmd/progtest: run with -n -r -f. Nothing here
# depends on the time, the directory or the environment.

def section(name): "== \(name)";
def grid: -3, -1.5, -0.75, -1e-9, 0, 1e-300, 0.1, 0.5, 1, 1.5, 2, 3.25, 10, 37.5, 1e5, 1e15;

# Every one-argument function of libm that jq has, at full precision.
section("libm, one argument"),
( [grid] as $xs
| {acos: [$xs[] | acos], acosh: [$xs[] | acosh], asin: [$xs[] | asin], asinh: [$xs[] | asinh], atan: [$xs[] | atan],
   atanh: [$xs[] | atanh], cbrt: [$xs[] | cbrt], ceil: [$xs[] | ceil], cos: [$xs[] | cos], cosh: [$xs[] | cosh],
   exp: [$xs[] | exp], exp10: [$xs[] | exp10], exp2: [$xs[] | exp2], expm1: [$xs[] | expm1], fabs: [$xs[] | fabs],
   floor: [$xs[] | floor], j0: [$xs[] | j0], j1: [$xs[] | j1], lgamma: [$xs[] | lgamma],
   lgamma_r: [$xs[] | lgamma_r], log: [$xs[] | log], log10: [$xs[] | log10], log1p: [$xs[] | log1p],
   log2: [$xs[] | log2], logb: [$xs[] | logb], nearbyint: [$xs[] | nearbyint], pow10: [$xs[] | pow10],
   rint: [$xs[] | rint], round: [$xs[] | round], significand: [$xs[] | significand], sin: [$xs[] | sin],
   sinh: [$xs[] | sinh], sqrt: [$xs[] | sqrt], tan: [$xs[] | tan], tanh: [$xs[] | tanh], tgamma: [$xs[] | tgamma],
   trunc: [$xs[] | trunc], y0: [$xs[] | y0], y1: [$xs[] | y1], frexp: [$xs[] | frexp], modf: [$xs[] | modf],
   erf: [$xs[] | erf], erfc: [$xs[] | erfc]}
| to_entries[] | "\(.key): \(.value | map(tojson) | join(" "))" ),

section("libm, two and three arguments"),
( [-2.5, -1, 0, 0.5, 3, 1e10] as $xs
| ( ["atan2", "copysign", "drem", "fdim", "fmax", "fmin", "fmod", "ldexp", "nextafter", "nexttoward", "pow", "scalb",
     "scalbln"] | join(" ") ),
  ( $xs[] as $a | $xs[] as $b
  | [$a, $b, atan2($a; $b), copysign($a; $b), drem($a; $b), fdim($a; $b), fmax($a; $b), fmin($a; $b), fmod($a; $b),
     ldexp($a; $b), nextafter($a; $b), nexttoward($a; $b), pow($a; $b), scalb($a; $b), scalbln($a; $b)]
  | map(tojson) | join(" ") ),
  ( [$xs[] as $a | fma($a; 3; 0.1), fma(0.1; $a; -$a)] | map(tojson) | join(" ") ),
  ( [range(0; 6) as $n | jn($n; 2.5), yn($n; 2.5)] | map(tojson) | join(" ") ) ),

section("numbers in and out"),
( "0.1 0.2 1e1000 -1e1000 1E-400 5e-324 2.2250738585072014e-308 1.7976931348623157e308 9007199254740993 "
  + "100000000000000000000000000000000000001 3.141592653589793238462643383279 0.30000000000000004 1e17 123456789012 "
  + "-0 0.000001 0.0000001 1.5e300 4.9406564584124654e-324 0.1e-5 12345678901234567890"
| split(" ")[] | . as $s | fromjson | [$s, tojson, (. + 0 | tojson), (. * 3 | tojson), (-. | tojson)] | join("  ") ),
( [range(0; 40)] | map(pow(2; .) / 3, pow(10; . - 20), 1 / (. + 1), (. * 1.1) % 7) | map(tojson) | join(" ") ),
( [1, 0.1] | map(. / 3) | tojson ),
( [nan, infinite, -infinite] | tojson ),
( [nan] | sort, (nan < nan), ([nan, 1] | min), (infinite | floor | tojson), (1e1000 | tojson) ),
( [limit(25; 1 | recurse(. * 1.61803398875))] | map(tostring) | join(",") ),
( [range(1; 30)] | map(. as $n | reduce range(1; $n + 1) as $i (1; . * $i)) | map(tojson) | join(" ") ),
( [1e3, 1000000, 1.0, 1.10, 100e-2] | tojson ),

section("integer arithmetic"),
( [range(-7; 8)] | map(. % 3, . % -4, (. / 2 | floor), (. * 1000003 % 65521)) | tojson ),
( [(5 % 0)?], (try (1 % 0) catch .), (try (1 / 0) catch .), (try ([] | implode) catch .), (try ({} | keys | .[0] | ltrimstr(1)) catch .) ),
( 9007199254740992 | [., . + 1, . + 2, . - 1] | map(tojson) | join(" ") ),
( [1, 2, 3] | [add, add / length, (map(. * .) | add | sqrt), min, max, (. | index(2)), (.[1:] | length)] | tojson ),

section("strings"),
( "The quick brown fox, \u00e9t\u00e9 na\u00efve \u65e5\u672c\u8a9e \ud83d\ude00 jumps"
| ., length, utf8bytelength, ascii_downcase, ascii_upcase, explode, (explode | reverse | implode),
  (split(" ") | map(length)), (split("") | unique | join("")), @base64, (@base64 | @base64d), @uri, @html, @sh, @json,
  ([.] | @csv), ([., 1, null, true] | @tsv), @text, ltrimstr("The "), rtrimstr("jumps"), (. * 2 | length),
  (indices("e")), (indices(" ")), ([match("\\p{Han}+"; "g").string]), test("FOX"; "i"), (sub("(?<a>quick) (?<b>brown)"; "\(.b) \(.a)")),
  (gsub("[aeiou]"; "*")), ([scan("\\b\\w")] | join("")), (capture("(?<first>\\w+) (?<second>\\w+)")),
  ([splits(", *")]), ([limit(3; match("o"; "g").offset)]), (.[4:9]), (.[-5:]), (tojson | fromjson == .) ),
( "\u0000\u001f\u007f\"\\/\b\f\n\r\t" | tojson, length, @json, explode ),
( [65, 66, 1114111, 128512, 233] | implode | ., explode, utf8bytelength ),
( "abc" | [., "ab", "abd", "b", "", "ABC", "abcd"] | sort, (map(. < "abc")), unique, group_by(length) | tojson ),
( "%41%zz" | try @uri catch ., (try ("=" | @base64d) catch .), ("YWJj" | @base64d), ("a,b\"c" | [., 1] | @csv) ),
( "x" * 0, ("ab" * 3), ("a-b-c" / "-"), ("" / ""), ("abc" | test("")), ("" | ascii_downcase | length) ),
( [range(0; 20)] | map(tostring | "0" * (3 - length) + .) | join("|") ),
( "test \("interpolation \(1 + 2) \([1, {"a": "b"}]) \(null)") done" ),
( "2015-03-05T23:51:47Z" | ., fromdate, (fromdate | todate), (strptime("%Y-%m-%dT%H:%M:%SZ")), (strptime("%Y-%m-%dT%H:%M:%SZ") | mktime) ),
( 1425599507, 0, 951782400, 4102444800, -86400, 1e9, 1234567890.75
| [., todate, gmtime, (gmtime | mktime), (localtime | mktime), strftime("%A, %B %d, %Y %j %U %H:%M:%S %Z %e %y %a %b %p %I"),
   strflocaltime("%c | %x | %X | %D | %F | %T | %s"), (gmtime | todate)] | tojson ),
( "10:20 on 4 Jul 1999", "23:59 on 31 Dec 2037" | strptime("%H:%M on %d %b %Y") | ., mktime, (mktime | todate) ),

section("structure"),
( {"a": [1, 2, {"b": null, "c": [true, false, "x"]}], "d": {"e": {"f": 1.5}}, "g": "h", "": 0, "\u00e9": [[]]}
| ., keys, keys_unsorted, length, to_entries, (paths | tojson), ([paths(scalars)] | length), ([..] | length),
  ([.. | numbers]), ([.. | scalars | type]), (tostream | tojson), (fromstream(tostream)), (. == fromstream(tostream)),
  (getpath(["a", 2, "c", 2])), (setpath(["a", 2, "b"]; 7) | .a[2]), (delpaths([["a", 0], ["d", "e"], ["zz"]])),
  (del(.a[0, 1], .g)), (to_entries | map(select(.value | type == "object")) | from_entries),
  (with_entries(.value |= type)), (walk(if type == "array" then length else . end)), (path(.. | select(type == "boolean"))),
  ([paths(type == "number")]), (.a | first, last, nth(1), (.[2].c | index("x")), (. | has(2)), (map(type))),
  (.d.e.f |= . * 2 | .d), (.a[2].c[1:] = ["y", "z"] | .a[2].c), (.a |= map(arrays // "s") | .a), (.g |= empty),
  (to_entries | map(.key) | sort_by(length) | tojson), (tojson | length), (@json | fromjson | has("d")),
  (input_line_number), ($__loc__), ([splits("a")?]), ((.. | numbers) |= . + 1 | .a[0]),
  (del(..| select(. == null)) | .a[2]), (map_values(empty) | length), (any, all), ([.[] | tostring | length]) ),
( [range(0; 30)] | map({k: (. % 5), v: (. * . % 11), s: ("n" + tostring)})
| (group_by(.k) | map({k: .[0].k, n: length, sum: (map(.v) | add), vs: (map(.v) | unique)}) | .[] | tojson),
  (unique_by(.v) | map(.s) | join(" ")), (sort_by(.v, -.k) | map(.s) | join(" ")), (min_by(.v).s), (max_by(.v).s),
  (map(.v) | [bsearch(4), bsearch(100)] | tojson), (INDEX(.s) | keys | length), ([limit(4; .[] | select(.v > 5) | .s)]),
  (map(.v) | [any(. > 9), all(. >= 0), (flatten | length), (. - [0, 1, 4] | length), (unique | length), (index(9)), (rindex(9))] | tojson),
  ([.[:5][] | .v] | combinations(2)?), (map(.v)[:6] | [combinations(2)] | length), ([.[:3][] | to_entries | length]),
  (reduce .[] as $o ({}; .[$o.s[0:2]] += $o.v) | tojson), ([foreach .[] as $o (0; . + $o.v; select(. % 7 == 0))] | tojson),
  (transpose? // "no transpose"), ([.[] | .v] | [_nwise(7)] | map(add) | tojson), (map(.k + 65) | implode) ),
( [[1, 2], [3, 4, 5], [], [6]] | transpose, flatten, (flatten(0) | length), add, (map(add)), (map(length) | add), [.[] | .[1]?], (.[1] | .[1:], .[:-1], .[-1:]) | tojson ),
( [3, 1, 2] | [., sort, reverse, (sort | reverse), (map(-.) | sort), (to_entries | map(.key)), ([.[] as $x | .[] as $y | $x * $y] | unique)] | tojson ),
( [{"a": 1, "b": [1, 2]}, {"a": 1, "b": [1, 2]}, {"a": null}, [], [1], "s", 1, 1.0, null, true, false, {}] | sort, unique, (map(type) | unique), group_by(type) | tojson ),
( {} | .a.b.c = 1 | .x[3] = "y" | .a.b.d += 2 | .a.b.c //= 5 | .n //= 5 | .x[1:2] = ["p", "q", "r"] | tojson ),
( null | [.[0]?, .a?, length, (. // "alt"), ([.[]?] | length), (try error("custom \(1)") catch .), (try error({"code": 42}) catch .code),
          (try (null | error) catch "null error"), ([.a?, .b?] | length), (label $out | 1, 2, break $out, 3), (first(range(10; 20))),
          (try ("a" | tonumber) catch "not a number"), ("12.50" | tonumber), ([] | first?) ] | tojson ),

section("control"),
( def fib: if . < 2 then . else (. - 1 | fib) + (. - 2 | fib) end;
  def ack(m; n): if m == 0 then n + 1 elif n == 0 then ack(m - 1; 1) else ack(m - 1; ack(m; n - 1)) end;
  def gcd(a; b): if b == 0 then a else gcd(b; a % b) end;
  def sieve: . as $n | reduce range(2; $n) as $i ([range(0; $n)] | .[0] = null | .[1] = null;
                 if .[$i] then reduce range($i * $i; $n; $i) as $j (.; .[$j] = null) else . end) | map(values);
  def hanoi(n; a; b; c): if n > 0 then hanoi(n - 1; a; c; b), "\(a)\(c)", hanoi(n - 1; b; a; c) else empty end;
  ([range(0; 22) | fib] | tojson), (ack(2; 3)), ([gcd(1071; 462), gcd(17; 5), gcd(0; 9)] | tojson),
  (300 | sieve | length, .[-5:]), ([hanoi(6; "a"; "b"; "c")] | length, (.[:9] | join(" "))),
  ([limit(12; 1 | repeat(. * 2))] | length), ([range(0; 10; 3)], [range(10; 0; -4)], [range(0; 1; 0.25)] | tojson),
  ([while(. < 100; . * 3)?] | length), ([1 | until(. > 1000; . * 7)]), ([recurse(if . < 4 then . + 1 else empty end)] | length),
  ([range(0; 100000)] | [length, add, (map(. % 7) | add), (map(select(. % 1000 == 0)) | length), (.[99990:] | add)] | tojson),
  (reduce range(0; 200000) as $i (0; . + ($i * $i % 13))), ([range(0; 3000) | tostring] | join("") | length),
  ([range(0; 2000)] | map({key: ("k" + tostring), value: .}) | from_entries | [length, (keys | .[1000]), .k1999, (to_entries | map(.value) | add)] | tojson),
  ([range(0; 50000)] | map(tostring) | sort | [.[0], .[1], .[25000], .[-1]] | tojson),
  ([range(0; 4000) | . * 2654435761 % 4294967296] | [min, max, (sort | .[2000]), (unique | length), (map(. % 2) | add)] | tojson),
  (getpath(["a", "b"]) | type), (try (getpath(["a"]) = 1 | tojson) catch .), ([getpath(["a"], ["b", 0])] | length),
  ($ENV | type), (env | type), (input_filename), ([splits("x")?] | length),
  (try input catch .), ([inputs] | length), (ltrimstr("x") | type), (@text "v\(1 + 1)"), (@json "j\("q\"")"), (@sh "echo \("a b'c")"),
  (builtins | length > 150), ("abs" | [. as $n | builtins[] | select(startswith($n))] | length >= 0),
  ([splits("")?] | length), (now | type) )
