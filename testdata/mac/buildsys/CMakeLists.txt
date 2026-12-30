# The project of greet.c and main.c for CMake, for TestMacOSBuildCMake
# (macdriver_test.go): what CMake asks a compiler on a Mac, and the three
# kinds of file that it has it link there. meson.build is the same for Meson.
cmake_minimum_required(VERSION 3.16)
project(hello C)

include(CheckIncludeFile)
include(CheckFunctionExists)
include(CheckTypeSize)
check_include_file(stdio.h HAVE_STDIO_H)
check_function_exists(strlcpy HAVE_STRLCPY)
check_function_exists(no_such_function HAVE_NO_SUCH_FUNCTION)
check_type_size(long SIZEOF_LONG)
if(NOT HAVE_STRLCPY OR HAVE_NO_SUCH_FUNCTION)
  message(FATAL_ERROR "the compiler does not answer as one for macOS")
endif()

add_library(greet SHARED greet.c)
set_target_properties(greet PROPERTIES VERSION 1.2.3 SOVERSION 1)
add_library(greet_static STATIC greet.c)
add_library(plugin MODULE greet.c)
set_target_properties(plugin PROPERTIES PREFIX "")

add_executable(hello main.c)
target_compile_definitions(hello PRIVATE HAVE_STRLCPY=1)
target_link_libraries(hello PRIVATE greet)
add_executable(hello_static main.c)
target_compile_definitions(hello_static PRIVATE HAVE_STRLCPY=1)
target_link_libraries(hello_static PRIVATE greet_static)

enable_testing()
add_test(NAME hello COMMAND hello)
add_test(NAME hello_static COMMAND hello_static)
set_tests_properties(hello hello_static PROPERTIES PASS_REGULAR_EXPRESSION "3 \\+ 4 = 7")
