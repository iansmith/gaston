-- Runs one file of Lua's test suite, which is given as the argument. The suite
-- prints timings, memory use and random seeds, so print is silenced: what is
-- compared is what io.write prints and whether an assertion fails.
_soft, _port, _nomsg = true, true, true
local name = ...
local say = io.write
-- Some tests look at print itself and need a C function; vararg.lua needs one
-- that returns nothing, and no C function of the library takes any arguments
-- and does that.
if name == "vararg.lua" then
  print = function() end
else
  print = coroutine.running
end
dofile(name)
say(name, " ok\n")
