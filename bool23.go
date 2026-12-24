package main

// bool23.go: bool, true and false are keywords of C2X (-std=c2x, -std=gnu2x).
// bool is _Bool, and the constants have that type: sizeof(true) is 1, where
// the macros of <stdbool.h>, which that header then does not define, are ints.
// In #if "true" is 1, as in GCC 13; any other name there is 0.

// boolConstant is the token of "true" or "false".
func boolConstant(word string, lval *yySymType) int {
	lval.ival, lval.kind, lval.flag = 0, TypeBool, false
	if word == "true" {
		lval.ival = 1
	}
	return NUM
}
