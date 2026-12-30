# The project of greet.c and main.c for Meson, for TestMacOSBuildMeson
# (macdriver_test.go): what Meson asks a compiler on a Mac, and the three
# kinds of file that it has it link there. CMakeLists.txt is the same for
# CMake.
project('hello', 'c', version: '1.2.3')

cc = meson.get_compiler('c')
if not cc.has_header('stdio.h')
  error('no stdio.h')
endif
if not cc.has_function('strlcpy') or cc.has_function('no_such_function')
  error('the compiler does not answer as one for macOS')
endif
if cc.sizeof('long') != 8
  error('long')
endif

greet = shared_library('greet', 'greet.c', version: '1.2.3', soversion: '1')
greet_static = static_library('greet_static', 'greet.c')
shared_module('plugin', 'greet.c', name_prefix: '', name_suffix: 'so')

hello = executable('hello', 'main.c', c_args: '-DHAVE_STRLCPY=1', link_with: greet)
hello_static = executable('hello_static', 'main.c', c_args: '-DHAVE_STRLCPY=1', link_with: greet_static)
test('hello', hello)
test('hello_static', hello_static)
