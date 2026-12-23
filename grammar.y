// grammar.y — C-minus grammar for the gaston compiler.
// Generate the parser with:  goyacc -o parser.go grammar.y
//
// S/R conflicts: ~8 from multi-keyword type specifiers (LONG LONG, UNSIGNED INT, etc.),
// all resolved correctly by default shift preference.
// Dangling-else resolved via %prec LOWER_THAN_ELSE.
%{
package main

import "fmt"
%}

%union {
	ival   int
	fval   float64
	sval   string
	node   *Node
	nodes  []*Node
	typ    *CType
	dspec  *DeclSpec
	declr  *Declarator
	declrs []*Declarator
	ctyp   *CType
	fdecl  *FunDeclarator
	tname  *TypeName
}

// Literals
%token <ival> NUM CHAR_LIT
%token <fval> FNUM
%token <sval> ID STRING_LIT

// Keywords
%token INT VOID IF ELSE WHILE RETURN FOR DO BREAK CONTINUE CONST CHAR EXTERN GOTO
%token LONG UNSIGNED SHORT FLOAT DOUBLE STRUCT SIZEOF ENUM UNION TYPEDEF STATIC VA_ARG TYPEOF INT128 SIGNED
%token SWITCH CASE DEFAULT
%token ATTR_PACKED
%token ATTR_WEAK
%token <ival> ATTR_ALIGNED
%token <sval> ATTR_SECTION ATTR_ALIAS
%token <ival> ALIGNAS_SPEC
%token ALIGNOF GENERIC
%token STATIC_ASSERT
%token ASM_KW
%token INLINE_KW
%token <sval> TYPENAME

// Multi-character operators
%token LE GE EQ NE LSHIFT RSHIFT
%token INC DEC PLUSEQ MINUSEQ STAREQ DIVEQ MODEQ
%token ANDEQ OREQ XOREQ SHLEQ SHREQ
%token ARROW ELLIPSIS
%token ANDAND OROR
%token QUESTION

// Types for non-terminals
%type <node>  program
%type <nodes> declaration var_declaration declaration_list params param_list id_list multi_init_id_list ptr_id_list
%type <nodes> struct_declaration field_list union_declaration enum_declaration enum_list typedef_declaration
%type <nodes> fp_param_types fp_param_type_list
%type <nodes> field
%type <ival>  const_int_expr const_int_ternary const_int_or const_int_and const_int_cmp const_int_shift const_int_add const_int_mul const_int_unary const_int_primary
%type <nodes> generic_assoc_list
%type <node>  generic_assoc
%type <node>  param compound_stmt postfix_expr enum_member fp_param_type
%type <nodes> block_item_list statement_list
%type <nodes> init_list
%type <node>  init_entry assign_expr
%type <node>  statement expression_stmt selection_stmt iteration_stmt for_stmt do_while_stmt switch_stmt case_item return_stmt break_stmt continue_stmt goto_stmt
%type <nodes> case_list
%type <node>  opt_expression
%type <node>  expression comma_expr primary_expr unary_expr cast_expr term additive_expression shift_expression
%type <node>  relational_expression equality_expression bitand_expression bitxor_expression bitor_expression
%type <node>  logical_and_expression logical_or_expression ternary_expression
%type <tname> type_name abstract_declarator abstract_array
%type <typ>   type_name_base
%type <nodes> args arg_list
%type <typ>   type_specifier
%type <sval>  assignop member_name
%type <dspec>  declaration_specifiers
%type <declr>  gd_declarator gd_init_declarator gd_param_declarator
%type <declrs> gd_init_declarator_list
%type <ctyp>   gd_pointer
%type <fdecl>  gd_fun_declarator
%type <sval>   local_fun_proto

// Resolve dangling-else: ELSE binds to the nearest IF.
%nonassoc LOWER_THAN_ELSE
%nonassoc ELSE

%%

program
	: declaration_list
		{ l := yylex.(*lexer)
		  // Prepend any anonymous struct defs created by cast expressions.
		  all := append(l.pendingStructDefs, $1...)
		  l.result = &Node{Kind: KindProgram, Children: all} }
	| /* empty */
		{ yylex.(*lexer).result = &Node{Kind: KindProgram} }
	;

declaration_list
	: declaration_list declaration
		{ $$ = append($1, $2...) }
	| declaration_list ';'
		{ $$ = $1 }
	| declaration
		{ $$ = $1 }
	| ';'
		{ $$ = nil }
	;

declaration
	: var_declaration    { $$ = $1 }
	/* _Alignas(N) on global variable declarations */
	| ALIGNAS_SPEC var_declaration
		{ for _, n := range $2 { n.Align = $1 }; $$ = $2 }
	/* Forward struct/union/enum declarations: struct Foo; */
	| STRUCT ID ';'    { $$ = nil }
	| UNION ID ';'     { $$ = nil }
	| ENUM ID ';'      { $$ = nil }
	| struct_declaration { $$ = $1 }
	| union_declaration  { $$ = $1 }
	| enum_declaration   { $$ = $1 }
	| typedef_declaration { $$ = $1 }
	/* GCC global inline assembly: __asm(...); or bare __asm__; — parse and discard */
	| ASM_KW '(' args ')' ';'  { $$ = nil }
	| ASM_KW ';'               { $$ = nil }
	| STATIC_ASSERT '(' const_int_expr ',' STRING_LIT ')' ';'
		{
			if $3 == 0 {
				yylex.(*lexer).Error(fmt.Sprintf("_Static_assert failed: %s", $5))
			}
			$$ = nil
		}
	| STATIC_ASSERT '(' const_int_expr ')' ';'
		{
			if $3 == 0 {
				yylex.(*lexer).Error("_Static_assert failed")
			}
			$$ = nil
		}
	/* ── Unified function definition: declaration_specifiers fun_declarator compound_stmt ── */
	| declaration_specifiers gd_fun_declarator compound_stmt
		{ n := applyDeclToFunNode($1, $2.Name, $2.PtrChain, $2.Params, $3)
		  if $2.ReturnsFuncPtr { n.Type = TypeFuncPtr; n.StructTag = ""; n.Pointee = funcTypeCType($1.BaseType, $2.RetFnParams) }
		  $$ = []*Node{n} }
	/* ── Unified function prototype: declaration_specifiers fun_declarator ';' ── */
	| declaration_specifiers gd_fun_declarator ';'
		{ n := applyDeclToFunNode($1, $2.Name, $2.PtrChain, $2.Params, nil)
		  if $2.ReturnsFuncPtr { n.Type = TypeFuncPtr; n.StructTag = ""; n.Pointee = funcTypeCType($1.BaseType, $2.RetFnParams) }
		  $$ = []*Node{n} }
	/* ── Multi-prototype: "static T f(T), g(T);" ── */
	| declaration_specifiers gd_fun_declarator ',' gd_fun_declarator ';'
		{ $$ = []*Node{
			applyDeclToFunNode($1, $2.Name, $2.PtrChain, $2.Params, nil),
			applyDeclToFunNode($1, $4.Name, $4.PtrChain, $4.Params, nil),
		} }
	/* ── __attribute__((weak)) function definitions ── */
	| ATTR_WEAK declaration_specifiers gd_fun_declarator compound_stmt
		{ n := applyDeclToFunNode($2, $3.Name, $3.PtrChain, $3.Params, $4); n.IsWeak = true; $$ = []*Node{n} }
	| ATTR_WEAK declaration_specifiers gd_fun_declarator ';'
		{ n := applyDeclToFunNode($2, $3.Name, $3.PtrChain, $3.Params, nil); n.IsWeak = true; $$ = []*Node{n} }
	| declaration_specifiers ATTR_WEAK gd_fun_declarator compound_stmt
		{ n := applyDeclToFunNode($1, $3.Name, $3.PtrChain, $3.Params, $4); n.IsWeak = true; $$ = []*Node{n} }
	| declaration_specifiers ATTR_WEAK gd_fun_declarator ';'
		{ n := applyDeclToFunNode($1, $3.Name, $3.PtrChain, $3.Params, nil); n.IsWeak = true; $$ = []*Node{n} }
	| declaration_specifiers gd_fun_declarator ATTR_WEAK compound_stmt
		{ n := applyDeclToFunNode($1, $2.Name, $2.PtrChain, $2.Params, $4); n.IsWeak = true; $$ = []*Node{n} }
	/* ── __attribute__((weak)) prototype with trailing attribute ── */
	| declaration_specifiers gd_fun_declarator ATTR_WEAK ';'
		{ n := applyDeclToFunNode($1, $2.Name, $2.PtrChain, $2.Params, nil); n.IsWeak = true; $$ = []*Node{n} }
	/* ── __attribute__((weak)) global variables ── */
	| ATTR_WEAK declaration_specifiers gd_init_declarator_list ';'
		{ nodes := buildDeclNodes($2, $3, yylex.(*lexer)); for _, n := range nodes { n.IsWeak = true }; $$ = nodes }
	/* ── trailing attribute on function prototype ── */
	| declaration_specifiers gd_fun_declarator ATTR_SECTION ';'
		{ n := applyDeclToFunNode($1, $2.Name, $2.PtrChain, $2.Params, nil); n.SectionName = $3; $$ = []*Node{n} }
	| declaration_specifiers gd_fun_declarator ATTR_ALIGNED ';'
		{ n := applyDeclToFunNode($1, $2.Name, $2.PtrChain, $2.Params, nil); n.Align = $3; $$ = []*Node{n} }
	/* ── __attribute__((section("name"))) — propagate section name into AST ── */
	| ATTR_SECTION declaration_specifiers gd_fun_declarator compound_stmt
		{ n := applyDeclToFunNode($2, $3.Name, $3.PtrChain, $3.Params, $4); n.SectionName = $1; $$ = []*Node{n} }
	| ATTR_SECTION declaration_specifiers gd_fun_declarator ';'
		{ n := applyDeclToFunNode($2, $3.Name, $3.PtrChain, $3.Params, nil); n.SectionName = $1; $$ = []*Node{n} }
	| ATTR_SECTION declaration_specifiers gd_init_declarator_list ';'
		{ nodes := buildDeclNodes($2, $3, yylex.(*lexer)); for _, n := range nodes { n.SectionName = $1 }; $$ = nodes }
	| declaration_specifiers ATTR_SECTION gd_init_declarator_list ';'
		{ nodes := buildDeclNodes($1, $3, yylex.(*lexer)); for _, n := range nodes { n.SectionName = $2 }; $$ = nodes }
	| declaration_specifiers ATTR_SECTION gd_fun_declarator compound_stmt
		{ n := applyDeclToFunNode($1, $3.Name, $3.PtrChain, $3.Params, $4); n.SectionName = $2; $$ = []*Node{n} }
	| declaration_specifiers ATTR_SECTION gd_fun_declarator ';'
		{ n := applyDeclToFunNode($1, $3.Name, $3.PtrChain, $3.Params, nil); n.SectionName = $2; $$ = []*Node{n} }
	/* ── __attribute__((aligned(N))) — propagate alignment into AST ── */
	| ATTR_ALIGNED declaration_specifiers gd_fun_declarator compound_stmt
		{ n := applyDeclToFunNode($2, $3.Name, $3.PtrChain, $3.Params, $4); n.Align = $1; $$ = []*Node{n} }
	| ATTR_ALIGNED declaration_specifiers gd_fun_declarator ';'
		{ n := applyDeclToFunNode($2, $3.Name, $3.PtrChain, $3.Params, nil); n.Align = $1; $$ = []*Node{n} }
	| ATTR_ALIGNED declaration_specifiers gd_init_declarator_list ';'
		{ nodes := buildDeclNodes($2, $3, yylex.(*lexer)); for _, n := range nodes { n.Align = $1 }; $$ = nodes }
	| declaration_specifiers ATTR_ALIGNED gd_init_declarator_list ';'
		{ nodes := buildDeclNodes($1, $3, yylex.(*lexer)); for _, n := range nodes { n.Align = $2 }; $$ = nodes }
	/* ── __attribute__((alias("target"))) — function and variable aliases ── */
	| declaration_specifiers gd_fun_declarator ATTR_ALIAS ';'
		{ n := applyDeclToFunNode($1, $2.Name, $2.PtrChain, $2.Params, nil); n.AliasTarget = $3; $$ = []*Node{n} }
	| declaration_specifiers gd_init_declarator_list ATTR_ALIAS ';'
		{ nodes := buildDeclNodes($1, $2, yylex.(*lexer)); for _, n := range nodes { n.AliasTarget = $3 }; $$ = nodes }
	/* ── Array of function pointers: extern T (*name[])(...); — e.g. __fini_array_start ── */
	| declaration_specifiers '(' '*' ID '[' ']' ')' '(' fp_param_types ')' ';'
		{ n := &Node{Kind: KindVarDecl, Name: $4, Type: TypePtr, IsExtern: true}
		  n.Pointee = funcPtrCType($1.BaseType, $9); $$ = []*Node{n} }
	| declaration_specifiers '(' '*' ID '[' ']' ')' '(' fp_param_types ')' ATTR_WEAK ';'
		{ n := &Node{Kind: KindVarDecl, Name: $4, Type: TypePtr, IsExtern: true, IsWeak: true}
		  n.Pointee = funcPtrCType($1.BaseType, $9); $$ = []*Node{n} }
	;

/* extern_declaration removed — forward declarations handled inline in declaration/block_item_list,
   extern variables/functions handled via declaration_specifiers path */


var_declaration
	: declaration_specifiers gd_init_declarator_list ';'
		{ $$ = buildDeclNodes($1, $2, yylex.(*lexer)) }
	;


init_list
	: init_entry
		{ $$ = []*Node{$1} }
	| init_list ',' init_entry
		{ $$ = append($1, $3) }
	;

init_entry
	: assign_expr
		{ $$ = &Node{Kind: KindInitEntry, Op: "", Children: []*Node{$1}} }
	| '.' ID '=' assign_expr
		{ $$ = &Node{Kind: KindInitEntry, Op: ".", Name: $2, Children: []*Node{$4}} }
	| '.' ID '.' ID '=' assign_expr
		/* Nested designator: .outer.inner = val — desugar to .outer = { .inner = val } */
		{ inner := &Node{Kind: KindInitEntry, Op: ".", Name: $4, Children: []*Node{$6}}
		  innerList := &Node{Kind: KindInitList, Children: []*Node{inner}}
		  $$ = &Node{Kind: KindInitEntry, Op: ".", Name: $2, Children: []*Node{innerList}} }
	| '.' ID '.' ID '.' ID '=' assign_expr
		/* Three-level nested designator: .a.b.c = val */
		{ innermost := &Node{Kind: KindInitEntry, Op: ".", Name: $6, Children: []*Node{$8}}
		  mid := &Node{Kind: KindInitEntry, Op: ".", Name: $4, Children: []*Node{
		      {Kind: KindInitList, Children: []*Node{innermost}}}}
		  outerList := &Node{Kind: KindInitList, Children: []*Node{mid}}
		  $$ = &Node{Kind: KindInitEntry, Op: ".", Name: $2, Children: []*Node{outerList}} }
	| '.' ID '=' '{' init_list '}'
		{ $$ = &Node{Kind: KindInitEntry, Op: ".", Name: $2, Children: []*Node{
		      {Kind: KindInitList, Children: $5}}} }
	| '.' ID '=' '{' init_list ',' '}'
		{ $$ = &Node{Kind: KindInitEntry, Op: ".", Name: $2, Children: []*Node{
		      {Kind: KindInitList, Children: $5}}} }
	| '[' const_int_expr ']' '=' assign_expr
		{ $$ = &Node{Kind: KindInitEntry, Op: "[", Val: $2, Children: []*Node{$5}} }
	| '[' const_int_expr ']' '=' '{' init_list '}'
		{ $$ = &Node{Kind: KindInitEntry, Op: "[", Val: $2, Children: []*Node{
		      {Kind: KindInitList, Children: $6}}} }
	| '{' init_list '}'
		{ $$ = &Node{Kind: KindInitEntry, Op: "", Children: []*Node{
		      {Kind: KindInitList, Children: $2}}} }
	| '{' init_list ',' '}'
		{ $$ = &Node{Kind: KindInitEntry, Op: "", Children: []*Node{
		      {Kind: KindInitList, Children: $2}}} }
	;

assign_expr
	: expression
		{ $$ = $1 }
	;

/* const_declaration removed — handled by var_declaration via declaration_specifiers */

type_specifier
	: INT                { $$ = leafCType(TypeInt) }
	| VOID               { $$ = leafCType(TypeVoid) }
	| CHAR               { $$ = leafCType(TypeChar) }
	| LONG               { $$ = leafCType(TypeLong) }
	| LONG LONG          { $$ = leafCType(TypeLong) }
	| LONG INT           { $$ = leafCType(TypeLong) }
	| LONG LONG INT      { $$ = leafCType(TypeLong) }
	| SHORT              { $$ = leafCType(TypeShort) }
	| SHORT INT          { $$ = leafCType(TypeShort) }
	| UNSIGNED           { $$ = leafCType(TypeUnsignedInt) }
	| UNSIGNED INT       { $$ = leafCType(TypeUnsignedInt) }
	| UNSIGNED LONG      { $$ = leafCType(TypeUnsignedLong) }
	| UNSIGNED LONG LONG { $$ = leafCType(TypeUnsignedLong) }
	| UNSIGNED LONG INT  { $$ = leafCType(TypeUnsignedLong) }
	| UNSIGNED LONG LONG INT { $$ = leafCType(TypeUnsignedLong) }
	| LONG UNSIGNED      { $$ = leafCType(TypeUnsignedLong) }
	| LONG UNSIGNED INT  { $$ = leafCType(TypeUnsignedLong) }
	| LONG LONG UNSIGNED { $$ = leafCType(TypeUnsignedLong) }
	| LONG LONG UNSIGNED INT { $$ = leafCType(TypeUnsignedLong) }
	| LONG SIGNED        { $$ = leafCType(TypeLong) }
	| LONG SIGNED INT    { $$ = leafCType(TypeLong) }
	| LONG LONG SIGNED   { $$ = leafCType(TypeLong) }
	| LONG LONG SIGNED INT { $$ = leafCType(TypeLong) }
	| UNSIGNED CHAR      { $$ = leafCType(TypeUnsignedChar) }
	/* Reversed type-specifier order: C permits specifier keywords in any
	   order (musl's __map_file.c uses "char unsigned"). Scoped narrowly to
	   this one reported case rather than every possible reordering. */
	| CHAR UNSIGNED      { $$ = leafCType(TypeUnsignedChar) }
	| UNSIGNED SHORT     { $$ = leafCType(TypeUnsignedShort) }
	| UNSIGNED SHORT INT { $$ = leafCType(TypeUnsignedShort) }
	| SHORT UNSIGNED     { $$ = leafCType(TypeUnsignedShort) }
	| SHORT UNSIGNED INT { $$ = leafCType(TypeUnsignedShort) }
	| FLOAT              { $$ = leafCType(TypeFloat) }
	| DOUBLE             { $$ = leafCType(TypeDouble) }
	| LONG DOUBLE        { $$ = leafCType(TypeLongDouble) }
	| SIGNED             { $$ = leafCType(TypeInt) }
	| SIGNED INT         { $$ = leafCType(TypeInt) }
	| SIGNED CHAR        { $$ = leafCType(TypeChar) }
	| SIGNED SHORT       { $$ = leafCType(TypeShort) }
	| SIGNED SHORT INT   { $$ = leafCType(TypeShort) }
	| SIGNED LONG        { $$ = leafCType(TypeLong) }
	| SIGNED LONG INT    { $$ = leafCType(TypeLong) }
	| SIGNED LONG LONG   { $$ = leafCType(TypeLong) }
	| SIGNED LONG LONG INT { $$ = leafCType(TypeLong) }
	| INT128             { $$ = leafCType(TypeInt128) }
	| UNSIGNED INT128    { $$ = leafCType(TypeUint128) }
	| INT128 UNSIGNED    { $$ = leafCType(TypeUint128) }
	| SIGNED INT128      { $$ = leafCType(TypeInt128) }
	| TYPENAME           { $$ = yylex.(*lexer).lookupTypedefCType($1) }
	| TYPEOF '(' expression ')'
		{ $$ = &CType{Kind: TypeTypeof, TypeofExpr: $3} }
	| TYPEOF '(' type_specifier ')'
		{ $$ = $3 }
	| TYPEOF '(' STRUCT ID ')'
		{ $$ = structCType($4) }
	| STRUCT ID
		{ $$ = structCType($2) }
	| UNION ID
		{ $$ = structCType($2) }
	| ENUM ID
		{ $$ = leafCType(TypeInt) }
	;


params
	: param_list { $$ = $1 }
	| VOID       { $$ = nil }
	|            { $$ = nil }
	;

param_list
	: param_list ',' param
		{ $$ = append($1, $3) }
	| param_list ',' ELLIPSIS
		{ $$ = append($1, &Node{Kind: KindParam, Type: TypeVoid, Name: "..."}) }
	| param
		{ $$ = []*Node{$1} }
	;

param
	: type_specifier ID
		{ $$ = ctNode(KindParam, $1, $2) }
	| type_specifier ID '[' const_int_expr ']' '[' const_int_expr ']'
		{ $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: $2, ElemType: $1.Kind, StructTag: $1.Tag, Dim2: $7} }
	| type_specifier ID '[' const_int_expr ']'
		{ $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: $2, ElemType: $1.Kind, StructTag: $1.Tag, Val: $4} }
	/* C99 static array parameter: T id[static N] — minimum-length promise;
	   codegen-identical to a pointer parameter, qualifier accepted and ignored. */
	| type_specifier ID '[' STATIC const_int_expr ']'
		{ $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: $2, ElemType: $1.Kind, StructTag: $1.Tag, Val: $5} }
	| type_specifier ID '[' ']'
		{ $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: $2, ElemType: $1.Kind, StructTag: $1.Tag} }
	| type_specifier '*' ID '[' ']'
		{ $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: $3, ElemType: TypePtr, ElemPointee: $1} }
	| type_specifier '*' ID
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: $3}; n.Pointee = $1; $$ = n }
	| type_specifier '*' '*' ID
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: $4}; n.Pointee = ptrCType($1); $$ = n }
	| type_specifier '*' '*' '*' ID
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: $5}; n.Pointee = ptrCType(ptrCType($1)); $$ = n }
	| STRUCT ID ID
		{ $$ = &Node{Kind: KindParam, Type: TypeStruct, Name: $3, StructTag: $2} }
	| CONST STRUCT ID ID
		{ $$ = &Node{Kind: KindParam, Type: TypeStruct, Name: $4, StructTag: $3} }
	| CONST STRUCT ID '*' ID
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: $5}; n.Pointee = structCType($3); $$ = n }
	| CONST STRUCT ID '*'
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: ""}; n.Pointee = structCType($3); $$ = n }
	| CONST STRUCT ID '*' '*'
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: ""}; n.Pointee = ptrCType(structCType($3)); $$ = n }
	| CONST STRUCT ID '*' '*' ID
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: $6}; n.Pointee = ptrCType(structCType($3)); $$ = n }
	| STRUCT ID '*' ID
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: $4}; n.Pointee = structCType($2); $$ = n }
	| STRUCT ID '*' '*' ID
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: $5}; n.Pointee = ptrCType(structCType($2)); $$ = n }
	| STRUCT ID '*' CONST '*' ID
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: $6}; n.Pointee = ptrCType(structCType($2)); $$ = n }
	| STRUCT ID '*' CONST '*'
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: ""}; n.Pointee = ptrCType(structCType($2)); $$ = n }
	| CONST type_specifier '*' ID
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: $4, IsConstTarget: true}; n.Pointee = $2; $$ = n }
	| type_specifier CONST '*' ID
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: $4, IsConstTarget: true}; n.Pointee = $1; $$ = n }
	/* Nameless pointer parameters (in extern / forward declarations) — only pointer forms
	   to avoid a R/R conflict with the "params: VOID" production for func(void). */
	| type_specifier '*'
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: ""}; n.Pointee = $1; $$ = n }
	| type_specifier '*' CONST ID
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: $4}; n.Pointee = $1; $$ = n }
	| CONST type_specifier '*' CONST ID
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: $5, IsConstTarget: true}; n.Pointee = $2; $$ = n }
	| CONST type_specifier '*' CONST ID '[' ']'
		{ $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: $5, ElemType: TypePtr, ElemPointee: $2} }
	| CONST type_specifier '*' CONST ID '[' const_int_expr ']'
		{ $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: $5, ElemType: TypePtr, ElemPointee: $2, Val: $7} }
	| CONST type_specifier '*' CONST
		{ n := &Node{Kind: KindParam, Type: TypePtr, IsConstTarget: true}; n.Pointee = $2; $$ = n }
	| type_specifier '*' CONST ID '[' ']'
		{ $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: $4, ElemType: TypePtr, ElemPointee: $1} }
	| type_specifier '*' CONST '[' ']'
		{ $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: "", ElemType: TypePtr, ElemPointee: $1} }
	| type_specifier '*' CONST ID '[' const_int_expr ']'
		{ $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: $4, ElemType: TypePtr, ElemPointee: $1, Val: $6} }
	| type_specifier '*' '*'
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: ""}; n.Pointee = ptrCType($1); $$ = n }
	| type_specifier '*' CONST '*'
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: ""}; n.Pointee = ptrCType($1); $$ = n }
	| type_specifier '*' CONST '*' ID
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: $5}; n.Pointee = ptrCType($1); $$ = n }
	| CONST type_specifier '*'
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: "", IsConstTarget: true}; n.Pointee = $2; $$ = n }
	| CONST type_specifier '*' '*'
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: ""}; n.Pointee = ptrCType($2); $$ = n }
	| CONST type_specifier '*' '*' ID
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: $5}; n.Pointee = ptrCType($2); $$ = n }
	| CONST type_specifier '*' CONST '*'
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: ""}; n.Pointee = ptrCType($2); $$ = n }
	| CONST type_specifier '*' CONST '*' ID
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: $6}; n.Pointee = ptrCType($2); $$ = n }
	/* Opaque/forward-declared type used as pointer parameter: __FILE *, some_opaque_t * */
	| ID '*'
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: ""}; n.Pointee = leafCType(TypeVoid); $$ = n }
	| ID '*' ID
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: $3}; n.Pointee = leafCType(TypeVoid); $$ = n }
	| STRUCT ID '*'
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: ""}; n.Pointee = structCType($2); $$ = n }
	| STRUCT ID '*' '*'
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: ""}; n.Pointee = ptrCType(structCType($2)); $$ = n }
	| STRUCT ID '*' '*' '*'
		{ n := &Node{Kind: KindParam, Type: TypePtr, Name: ""}; n.Pointee = ptrCType(ptrCType(structCType($2))); $$ = n }
	/* Nameless scalar parameters — use specific tokens to avoid VOID conflict */
	| ENUM ID     { $$ = &Node{Kind: KindParam, Type: TypeInt,         Name: ""} }
	| ENUM ID ID  { $$ = &Node{Kind: KindParam, Type: TypeInt,         Name: $3} }
	| INT         { $$ = &Node{Kind: KindParam, Type: TypeInt,         Name: ""} }
	| CHAR        { $$ = &Node{Kind: KindParam, Type: TypeChar,        Name: ""} }
	| LONG        { $$ = &Node{Kind: KindParam, Type: TypeLong,        Name: ""} }
	| LONG LONG   { $$ = &Node{Kind: KindParam, Type: TypeLong,        Name: ""} }
	| LONG INT    { $$ = &Node{Kind: KindParam, Type: TypeLong,        Name: ""} }
	| LONG DOUBLE { $$ = &Node{Kind: KindParam, Type: TypeLongDouble,  Name: ""} }
	| SHORT       { $$ = &Node{Kind: KindParam, Type: TypeShort,       Name: ""} }
	| SHORT INT   { $$ = &Node{Kind: KindParam, Type: TypeShort,       Name: ""} }
	| FLOAT       { $$ = &Node{Kind: KindParam, Type: TypeFloat,       Name: ""} }
	| DOUBLE      { $$ = &Node{Kind: KindParam, Type: TypeDouble,      Name: ""} }
	| UNSIGNED    { $$ = &Node{Kind: KindParam, Type: TypeUnsignedInt, Name: ""} }
	| UNSIGNED INT   { $$ = &Node{Kind: KindParam, Type: TypeUnsignedInt,  Name: ""} }
	| UNSIGNED LONG  { $$ = &Node{Kind: KindParam, Type: TypeUnsignedLong, Name: ""} }
	| UNSIGNED CHAR  { $$ = &Node{Kind: KindParam, Type: TypeUnsignedChar, Name: ""} }
	| UNSIGNED SHORT { $$ = &Node{Kind: KindParam, Type: TypeUnsignedShort, Name: ""} }
	| UNSIGNED SHORT '[' const_int_expr ']' { $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: "", ElemType: TypeUnsignedShort, Val: $4} }
	| UNSIGNED SHORT ID '[' const_int_expr ']' { $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: $3, ElemType: TypeUnsignedShort, Val: $5} }
	| SIGNED         { $$ = &Node{Kind: KindParam, Type: TypeInt,      Name: ""} }
	| SIGNED INT     { $$ = &Node{Kind: KindParam, Type: TypeInt,      Name: ""} }
	| SIGNED CHAR    { $$ = &Node{Kind: KindParam, Type: TypeChar,     Name: ""} }
	| SIGNED LONG    { $$ = &Node{Kind: KindParam, Type: TypeLong,     Name: ""} }
	| INT128         { $$ = &Node{Kind: KindParam, Type: TypeInt128,   Name: ""} }
	| UNSIGNED INT128 { $$ = &Node{Kind: KindParam, Type: TypeUint128, Name: ""} }
	| TYPENAME {
			ct := yylex.(*lexer).lookupTypedefCType($1)
			n := &Node{Kind: KindParam, Type: ct.Kind, Name: "", StructTag: ct.Tag}
			n.Pointee = ct.valuePointee()
			$$ = n }
	| type_specifier '(' '*' ID ')' '(' fp_param_types ')'
		{ $$ = funcPtrNode(KindParam, $4, $1, $7) }
	| type_specifier '(' '*' ')' '(' fp_param_types ')'
		{ $$ = funcPtrNode(KindParam, "", $1, $6) }
	/* Pointer-returning function-pointer params: T *(*id)(...) and T *(*)(...)
	   — the pthread_create shape, void *(*)(void *). */
	| type_specifier '*' '(' '*' ID ')' '(' fp_param_types ')'
		{ $$ = funcPtrNode(KindParam, $5, ptrCType($1), $8) }
	| type_specifier '*' '(' '*' ')' '(' fp_param_types ')'
		{ $$ = funcPtrNode(KindParam, "", ptrCType($1), $7) }
	/* Function pointer parameter returning struct pointer: struct T *(*fn)(params) */
	| STRUCT ID '*' '(' '*' ID ')' '(' fp_param_types ')'
		{ $$ = funcPtrNode(KindParam, $6, ptrCType(structCType($2)), $9) }
	| STRUCT ID '*' '(' '*' ')' '(' fp_param_types ')'
		{ $$ = funcPtrNode(KindParam, "", ptrCType(structCType($2)), $8) }
	/* Nameless sized/unsized array parameters: e.g. "unsigned short[3]", "regmatch_t[]" */
	| type_specifier '[' const_int_expr ']'
		{ $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: "", ElemType: $1.Kind, StructTag: $1.Tag, Val: $3} }
	| type_specifier '[' ']'
		{ $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: "", ElemType: $1.Kind, StructTag: $1.Tag} }
	/* const-qualified scalar parameters: "const int32_t e" */
	| CONST type_specifier ID
		{ $$ = ctNode(KindParam, $2, $3) }
	| CONST type_specifier
		{ $$ = ctNode(KindParam, $2, "") }
	/* const struct array params: "const struct timespec[2]" */
	| CONST STRUCT ID '[' const_int_expr ']'
		{ $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: "", ElemType: TypeStruct, ElemPointee: structCType($3), Val: $5} }
	| CONST STRUCT ID ID '[' const_int_expr ']'
		{ $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: $4, ElemType: TypeStruct, ElemPointee: structCType($3), Val: $6} }
	/* Bare (nameless) struct/union value parameters: int f(pid_t, int, union sigval); */
	| STRUCT ID
		{ $$ = &Node{Kind: KindParam, Type: TypeStruct, Name: "", StructTag: $2} }
	| UNION ID
		{ $$ = &Node{Kind: KindParam, Type: TypeStruct, Name: "", StructTag: $2} }
	/* Named struct-typed array parameters, plain and C99 [static N]:
	   musl's lookup.h __lookup_serv(struct service buf[static MAXSERVS], ...). */
	| STRUCT ID ID '[' const_int_expr ']'
		{ $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: $3, ElemType: TypeStruct, StructTag: $2, Val: $5} }
	| STRUCT ID ID '[' STATIC const_int_expr ']'
		{ $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: $3, ElemType: TypeStruct, StructTag: $2, Val: $6} }
	| CONST STRUCT ID ID '[' STATIC const_int_expr ']'
		{ $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: $4, ElemType: TypeStruct, StructTag: $3, Val: $7} }
	;

compound_stmt
	: '{' block_item_list '}'
		{ $$ = &Node{Kind: KindCompound, Children: $2} }
	;

/* C99-style block: declarations and statements may be freely mixed. */
block_item_list
	: block_item_list statement
		{ $$ = append($1, $2) }
	| block_item_list var_declaration
		{ $$ = append($1, $2...) }
	/* _Alignas(N) local variable declaration */
	| block_item_list ALIGNAS_SPEC var_declaration
		{ for _, n := range $3 { n.Align = $2 }; $$ = append($1, $3...) }
	/* __attribute__((aligned(N))) local variable declaration */
	| block_item_list ATTR_ALIGNED var_declaration
		{ for _, n := range $3 { n.Align = $2 }; $$ = append($1, $3...) }
	/* const_declaration merged into var_declaration */
	| block_item_list declaration_specifiers local_fun_proto ';'
		{ fn := applyDeclToFunNode($2, $3, nil, nil, nil); $$ = append($1, fn) }
	| block_item_list declaration_specifiers local_fun_proto ATTR_WEAK ';'
		{ fn := applyDeclToFunNode($2, $3, nil, nil, nil); fn.IsWeak = true; $$ = append($1, fn) }
	| block_item_list declaration_specifiers local_fun_proto ATTR_SECTION ';'
		{ fn := applyDeclToFunNode($2, $3, nil, nil, nil); fn.SectionName = $4; $$ = append($1, fn) }
	| block_item_list declaration_specifiers local_fun_proto ATTR_ALIGNED ';'
		{ fn := applyDeclToFunNode($2, $3, nil, nil, nil); $$ = append($1, fn) }
	| block_item_list STRUCT ID ';'
		{ $$ = $1 }
	| block_item_list UNION ID ';'
		{ $$ = $1 }
	| block_item_list ENUM ID ';'
		{ $$ = $1 }
	/* Local anonymous enum declaration: enum { A, B, C }; — defines constants in local scope */
	| block_item_list ENUM '{' enum_list '}' ';'
		{ $$ = append($1, $4...) }
	| block_item_list ENUM ID '{' enum_list '}' ';'
		{ $$ = append($1, $5...) }
	/* Local struct/union type declaration (no variable): struct Foo { ... }; inside a function */
	| block_item_list struct_declaration
		{ $$ = append($1, $2...) }
	| block_item_list union_declaration
		{ $$ = append($1, $2...) }
	/* Local typedef declaration */
	| block_item_list typedef_declaration
		{ $$ = $1 }
	/* GCC inline assembly: __asm(...); or bare __asm__; — parse and discard */
	| block_item_list ASM_KW '(' args ')' ';'
		{ $$ = $1 }
	| block_item_list ASM_KW ';'
		{ $$ = $1 }
	| block_item_list STATIC_ASSERT '(' const_int_expr ',' STRING_LIT ')' ';'
		{
			if $4 == 0 {
				yylex.(*lexer).Error(fmt.Sprintf("_Static_assert failed: %s", $6))
			}
			$$ = $1
		}
	| block_item_list STATIC_ASSERT '(' const_int_expr ')' ';'
		{
			if $4 == 0 {
				yylex.(*lexer).Error("_Static_assert failed")
			}
			$$ = $1
		}
	| /* empty */
		{ $$ = nil }
	;

id_list
	: id_list ',' ID
		{ $$ = append($1, &Node{Kind: KindVar, Name: $3}) }
	| id_list ',' ID '[' const_int_expr ']'
		{ $$ = append($1, &Node{Kind: KindVar, Name: $3, Val: $5, Type: TypeIntArray}) }
	/* ── Allow "a, b, c = val, d, e" — id_list with an initialized item in the middle/end ── */
	| id_list ',' ID '=' expression
		{ $$ = append($1, &Node{Kind: KindVarDecl, Name: $3, Children: []*Node{$5}}) }
	| ID ',' ID
		{ $$ = []*Node{{Kind: KindVar, Name: $1}, {Kind: KindVar, Name: $3}} }
	;

/* ptr_id_list: comma-separated pointer declarators for struct fields.
   Used for patterns like: int *a, *b, *c; */
ptr_id_list
	: '*' ID
		{ $$ = []*Node{{Kind: KindVar, Name: $2}} }
	| ptr_id_list ',' '*' ID
		{ $$ = append($1, &Node{Kind: KindVar, Name: $4}) }
	;

/* multi_init_id_list: two or more declarators separated by commas.
   Requires at least two entries to avoid ambiguity with the single-var rules.
   Supports: ID=expr, bare ID, ID[]=init, ID[N]=init, ID[N] items. */
multi_init_id_list
	/* ── Base cases involving arrays (no initializer on first element) ── */
	: ID ',' ID '[' const_int_expr ']'
		{ $$ = []*Node{
			{Kind: KindVarDecl, Name: $1},
			{Kind: KindVarDecl, Type: TypeIntArray, Name: $3, Val: $5},
		} }
	| ID '[' const_int_expr ']' ',' ID
		{ $$ = []*Node{
			{Kind: KindVarDecl, Type: TypeIntArray, Name: $1, Val: $3},
			{Kind: KindVarDecl, Name: $6},
		} }
	/* ── Base: two initialized items ── */
	| ID '=' expression ',' ID '=' expression
		{ $$ = []*Node{
			{Kind: KindVarDecl, Name: $1, Children: []*Node{$3}},
			{Kind: KindVarDecl, Name: $5, Children: []*Node{$7}},
		} }
	/* first item init, second item bare ID */
	| ID '=' expression ',' ID
		{ $$ = []*Node{
			{Kind: KindVarDecl, Name: $1, Children: []*Node{$3}},
			{Kind: KindVarDecl, Name: $5},
		} }
	/* first item init, second item unsized array with init list */
	| ID '=' expression ',' ID '[' ']' '=' '{' init_list '}'
		{ $$ = []*Node{
			{Kind: KindVarDecl, Name: $1, Children: []*Node{$3}},
			{Kind: KindVarDecl, Type: TypeIntArray, Name: $5, Val: 0,
			 Children: []*Node{{Kind: KindInitList, Children: $10}}},
		} }
	| ID '=' expression ',' ID '[' ']' '=' '{' init_list ',' '}'
		{ $$ = []*Node{
			{Kind: KindVarDecl, Name: $1, Children: []*Node{$3}},
			{Kind: KindVarDecl, Type: TypeIntArray, Name: $5, Val: 0,
			 Children: []*Node{{Kind: KindInitList, Children: $10}}},
		} }
	/* extend with another initialized item */
	| multi_init_id_list ',' ID '=' expression
		{ $$ = append($1, &Node{Kind: KindVarDecl, Name: $3, Children: []*Node{$5}}) }
	/* extend with bare uninitialized ID */
	| multi_init_id_list ',' ID
		{ $$ = append($1, &Node{Kind: KindVarDecl, Name: $3}) }
	/* extend with unsized array + init list */
	| multi_init_id_list ',' ID '[' ']' '=' '{' init_list '}'
		{ $$ = append($1, &Node{Kind: KindVarDecl, Type: TypeIntArray, Name: $3, Val: 0,
		    Children: []*Node{{Kind: KindInitList, Children: $8}}}) }
	| multi_init_id_list ',' ID '[' ']' '=' '{' init_list ',' '}'
		{ $$ = append($1, &Node{Kind: KindVarDecl, Type: TypeIntArray, Name: $3, Val: 0,
		    Children: []*Node{{Kind: KindInitList, Children: $8}}}) }
	/* extend with sized array (no initializer) */
	| multi_init_id_list ',' ID '[' const_int_expr ']'
		{ $$ = append($1, &Node{Kind: KindVarDecl, Type: TypeIntArray, Name: $3, Val: $5}) }
	;

statement_list
	: statement_list statement
		{ $$ = append($1, $2) }
	| /* empty */
		{ $$ = nil }
	;

statement
	: expression_stmt { $$ = $1 }
	| compound_stmt   { $$ = $1 }
	| selection_stmt  { $$ = $1 }
	| iteration_stmt  { $$ = $1 }
	| for_stmt        { $$ = $1 }
	| do_while_stmt   { $$ = $1 }
	| switch_stmt     { $$ = $1 }
	| return_stmt     { $$ = $1 }
	| break_stmt      { $$ = $1 }
	| continue_stmt   { $$ = $1 }
	| goto_stmt       { $$ = $1 }
	| ID ':' statement
		{ $$ = &Node{Kind: KindLabel, Name: $1, Children: []*Node{$3}} }
	;

expression_stmt
	: comma_expr ';' { $$ = &Node{Kind: KindExprStmt, Children: []*Node{$1}} }
	| ';'            { $$ = &Node{Kind: KindExprStmt} }
	;

selection_stmt
	: IF '(' expression ')' statement %prec LOWER_THAN_ELSE
		{ $$ = &Node{Kind: KindSelection, Children: []*Node{$3, $5}} }
	| IF '(' expression ')' statement ELSE statement
		{ $$ = &Node{Kind: KindSelection, Children: []*Node{$3, $5, $7}} }
	;

iteration_stmt
	: WHILE '(' comma_expr ')' statement
		{ $$ = &Node{Kind: KindIteration, Children: []*Node{$3, $5}} }
	;

for_stmt
	: FOR '(' opt_expression ';' opt_expression ';' opt_expression ')' statement
		{ $$ = &Node{Kind: KindFor, Children: []*Node{$3, $5, $7, $9}} }
	/* C99: for (type var = init; cond; post) — variable declared in for-init */
	| FOR '(' var_declaration opt_expression ';' opt_expression ')' statement
		{ init := &Node{Kind: KindCompound, Children: $3}
		  $$ = &Node{Kind: KindFor, Children: []*Node{init, $4, $6, $8}} }
	| FOR '(' var_declaration opt_expression ';' expression ',' expression ')' statement
		{ init := &Node{Kind: KindCompound, Children: $3}
		  inc := &Node{Kind: KindCompound, Children: []*Node{
		      {Kind: KindExprStmt, Children: []*Node{$6}},
		      {Kind: KindExprStmt, Children: []*Node{$8}}}}
		  $$ = &Node{Kind: KindFor, Children: []*Node{init, $4, inc, $10}} }
	| FOR '(' var_declaration opt_expression ';' expression ',' expression ',' expression ')' statement
		{ init := &Node{Kind: KindCompound, Children: $3}
		  inc := &Node{Kind: KindCompound, Children: []*Node{
		      {Kind: KindExprStmt, Children: []*Node{$6}},
		      {Kind: KindExprStmt, Children: []*Node{$8}},
		      {Kind: KindExprStmt, Children: []*Node{$10}}}}
		  $$ = &Node{Kind: KindFor, Children: []*Node{init, $4, inc, $12}} }
	/* ── For loop with comma expression in increment: "for (i=0; cond; i++, j++)" ── */
	| FOR '(' opt_expression ';' opt_expression ';' expression ',' expression ')' statement
		{ inc := &Node{Kind: KindCompound, Children: []*Node{
		      &Node{Kind: KindExprStmt, Children: []*Node{$7}},
		      &Node{Kind: KindExprStmt, Children: []*Node{$9}}}}
		  $$ = &Node{Kind: KindFor, Children: []*Node{$3, $5, inc, $11}} }
	| FOR '(' opt_expression ';' opt_expression ';' expression ',' expression ',' expression ')' statement
		{ inc := &Node{Kind: KindCompound, Children: []*Node{
		      &Node{Kind: KindExprStmt, Children: []*Node{$7}},
		      &Node{Kind: KindExprStmt, Children: []*Node{$9}},
		      &Node{Kind: KindExprStmt, Children: []*Node{$11}}}}
		  $$ = &Node{Kind: KindFor, Children: []*Node{$3, $5, inc, $13}} }
	/* ── For loop with comma expression in init: "for (a=x, b=y; ...)" ── */
	| FOR '(' expression ',' expression ';' opt_expression ';' opt_expression ')' statement
		{ init := &Node{Kind: KindExprStmt, Children: []*Node{$3}}
		  init2 := &Node{Kind: KindExprStmt, Children: []*Node{$5}}
		  $$ = &Node{Kind: KindFor, Children: []*Node{
		      &Node{Kind: KindCompound, Children: []*Node{init, init2}}, $7, $9, $11}} }
	| FOR '(' expression ',' expression ',' expression ';' opt_expression ';' opt_expression ')' statement
		{ init := &Node{Kind: KindExprStmt, Children: []*Node{$3}}
		  init2 := &Node{Kind: KindExprStmt, Children: []*Node{$5}}
		  init3 := &Node{Kind: KindExprStmt, Children: []*Node{$7}}
		  $$ = &Node{Kind: KindFor, Children: []*Node{
		      &Node{Kind: KindCompound, Children: []*Node{init, init2, init3}}, $9, $11, $13}} }
	/* ── For loop with comma init (2) AND comma increment (2) ── */
	| FOR '(' expression ',' expression ';' opt_expression ';' expression ',' expression ')' statement
		{ init := &Node{Kind: KindCompound, Children: []*Node{
		      &Node{Kind: KindExprStmt, Children: []*Node{$3}},
		      &Node{Kind: KindExprStmt, Children: []*Node{$5}}}}
		  inc := &Node{Kind: KindCompound, Children: []*Node{
		      &Node{Kind: KindExprStmt, Children: []*Node{$9}},
		      &Node{Kind: KindExprStmt, Children: []*Node{$11}}}}
		  $$ = &Node{Kind: KindFor, Children: []*Node{init, $7, inc, $13}} }
	/* ── For loop with comma init (3) AND comma increment (2) ── */
	| FOR '(' expression ',' expression ',' expression ';' opt_expression ';' expression ',' expression ')' statement
		{ init := &Node{Kind: KindCompound, Children: []*Node{
		      &Node{Kind: KindExprStmt, Children: []*Node{$3}},
		      &Node{Kind: KindExprStmt, Children: []*Node{$5}},
		      &Node{Kind: KindExprStmt, Children: []*Node{$7}}}}
		  inc := &Node{Kind: KindCompound, Children: []*Node{
		      &Node{Kind: KindExprStmt, Children: []*Node{$11}},
		      &Node{Kind: KindExprStmt, Children: []*Node{$13}}}}
		  $$ = &Node{Kind: KindFor, Children: []*Node{init, $9, inc, $15}} }
	;

do_while_stmt
	: DO statement WHILE '(' expression ')' ';'
		{ $$ = &Node{Kind: KindDoWhile, Children: []*Node{$2, $5}} }
	;

switch_stmt
	: SWITCH '(' expression ')' '{' case_list '}'
		{ $$ = &Node{Kind: KindSwitch, Children: append([]*Node{$3}, $6...)} }
	;

case_list
	: case_list case_item
		{ $$ = append($1, $2) }
	| /* empty */
		{ $$ = nil }
	;

case_item
	: CASE expression ':' block_item_list
		{ $$ = &Node{Kind: KindCase, Children: append([]*Node{$2}, $4...)} }
	| DEFAULT ':' block_item_list
		{ $$ = &Node{Kind: KindCase, Val: -1, Children: $3} }
	;

goto_stmt
	: GOTO ID ';'
		{ $$ = &Node{Kind: KindGoto, Name: $2} }
	| GOTO '*' expression ';'
		{ $$ = &Node{Kind: KindIndirectGoto, Children: []*Node{$3}} }
	;

break_stmt
	: BREAK ';'
		{ $$ = &Node{Kind: KindBreak} }
	;

continue_stmt
	: CONTINUE ';'
		{ $$ = &Node{Kind: KindContinue} }
	;

opt_expression
	: expression { $$ = $1 }
	| /* empty */ { $$ = nil }
	;

return_stmt
	: RETURN ';'
		{ $$ = &Node{Kind: KindReturn} }
	| RETURN expression ';'
		{ $$ = &Node{Kind: KindReturn, Children: []*Node{$2}} }
	;

/* ── Expressions, layered as in C11 §6.5 ─────────────────────────────────
   "expression" is the assignment-expression (no top-level comma);
   "comma_expr" is the full expression. */
primary_expr
	: ID                  { $$ = &Node{Kind: KindVar, Name: $1} }
	| NUM                 { $$ = &Node{Kind: KindNum, Val: $1} }
	| FNUM                { $$ = &Node{Kind: KindFNum, FVal: $1} }
	| CHAR_LIT            { $$ = &Node{Kind: KindCharLit, Val: $1, Type: TypeInt} }
	| STRING_LIT          { $$ = &Node{Kind: KindStrLit, Name: $1, Type: TypeCharPtr} }
	| '(' comma_expr ')'  { $$ = $2 }
	/* ── Statement expressions (GCC extension) ── */
	| '(' '{' block_item_list '}' ')'
		{ $$ = &Node{Kind: KindStmtExpr, Children: $3} }
	| GENERIC '(' expression ',' generic_assoc_list ')'
		{ $$ = &Node{Kind: KindGeneric, Children: append([]*Node{$3}, $5...)} }
	| VA_ARG '(' expression ',' type_name ')'
		{ $$ = $5.node(KindVAArg); $$.Children = []*Node{$3} }
	;

postfix_expr
	: primary_expr
		{ $$ = $1 }
	| postfix_expr '[' comma_expr ']'
		{ $$ = indexNode($1, $3) }
	| postfix_expr '(' args ')'
		{ $$ = callNode($1, $3) }
	| postfix_expr ARROW member_name
		{ $$ = &Node{Kind: KindFieldAccess, Op: "->", Name: $3, Children: []*Node{$1}} }
	| postfix_expr '.' member_name
		{ $$ = &Node{Kind: KindFieldAccess, Op: ".", Name: $3, Children: []*Node{$1}} }
	| postfix_expr INC
		{ $$ = &Node{Kind: KindPostInc, Children: []*Node{$1}} }
	| postfix_expr DEC
		{ $$ = &Node{Kind: KindPostDec, Children: []*Node{$1}} }
	/* ── Compound literals (C99 §6.5.2.5) ── */
	| '(' type_name ')' '{' init_list '}'
		{ $$ = compoundLitNode($2, $5) }
	| '(' type_name ')' '{' init_list ',' '}'
		{ $$ = compoundLitNode($2, $5) }
	| '(' type_name ')' '{' '}'
		{ $$ = compoundLitNode($2, nil) }
	;

unary_expr
	: postfix_expr        { $$ = $1 }
	| INC unary_expr      { $$ = &Node{Kind: KindPreInc, Children: []*Node{$2}} }
	| DEC unary_expr      { $$ = &Node{Kind: KindPreDec, Children: []*Node{$2}} }
	| '&' cast_expr       { $$ = &Node{Kind: KindAddrOf, Children: []*Node{$2}} }
	| '*' cast_expr       { $$ = &Node{Kind: KindDeref, Children: []*Node{$2}} }
	| '+' cast_expr       { $$ = &Node{Kind: KindUnary, Op: "+", Children: []*Node{$2}} }
	| '-' cast_expr       { $$ = &Node{Kind: KindUnary, Op: "-", Children: []*Node{$2}} }
	| '~' cast_expr       { $$ = &Node{Kind: KindUnary, Op: "~", Children: []*Node{$2}} }
	| '!' cast_expr       { $$ = &Node{Kind: KindUnary, Op: "!", Children: []*Node{$2}} }
	| ANDAND ID           { $$ = &Node{Kind: KindLabelAddr, Name: $2, Type: TypePtr} }
	| SIZEOF unary_expr   { $$ = &Node{Kind: KindSizeof, Children: []*Node{$2}} }
	| SIZEOF '(' type_name ')'
		{ $$ = $3.node(KindSizeof) }
	| ALIGNOF unary_expr  { $$ = &Node{Kind: KindAlignof, Children: []*Node{$2}} }
	| ALIGNOF '(' type_name ')'
		{ $$ = $3.node(KindAlignof) }
	;

cast_expr
	: unary_expr          { $$ = $1 }
	| '(' type_name ')' cast_expr
		{ $$ = $2.node(KindCast); $$.Children = []*Node{$4} }
	;

term
	: cast_expr                              { $$ = $1 }
	| term '*' cast_expr                     { $$ = binNode("*", $1, $3) }
	| term '/' cast_expr                     { $$ = binNode("/", $1, $3) }
	| term '%' cast_expr                     { $$ = binNode("%", $1, $3) }
	;

additive_expression
	: term                                   { $$ = $1 }
	| additive_expression '+' term           { $$ = binNode("+", $1, $3) }
	| additive_expression '-' term           { $$ = binNode("-", $1, $3) }
	;

shift_expression
	: additive_expression                    { $$ = $1 }
	| shift_expression LSHIFT additive_expression  { $$ = binNode("<<", $1, $3) }
	| shift_expression RSHIFT additive_expression  { $$ = binNode(">>", $1, $3) }
	;

relational_expression
	: shift_expression                       { $$ = $1 }
	| relational_expression '<' shift_expression   { $$ = binNode("<", $1, $3) }
	| relational_expression '>' shift_expression   { $$ = binNode(">", $1, $3) }
	| relational_expression LE shift_expression    { $$ = binNode("<=", $1, $3) }
	| relational_expression GE shift_expression    { $$ = binNode(">=", $1, $3) }
	;

equality_expression
	: relational_expression                  { $$ = $1 }
	| equality_expression EQ relational_expression { $$ = binNode("==", $1, $3) }
	| equality_expression NE relational_expression { $$ = binNode("!=", $1, $3) }
	;

bitand_expression
	: equality_expression                    { $$ = $1 }
	| bitand_expression '&' equality_expression    { $$ = binNode("&", $1, $3) }
	;

bitxor_expression
	: bitand_expression                      { $$ = $1 }
	| bitxor_expression '^' bitand_expression      { $$ = binNode("^", $1, $3) }
	;

bitor_expression
	: bitxor_expression                      { $$ = $1 }
	| bitor_expression '|' bitxor_expression       { $$ = binNode("|", $1, $3) }
	;

logical_and_expression
	: bitor_expression                       { $$ = $1 }
	| logical_and_expression ANDAND bitor_expression
		{ $$ = &Node{Kind: KindLogAnd, Children: []*Node{$1, $3}} }
	;

logical_or_expression
	: logical_and_expression                 { $$ = $1 }
	| logical_or_expression OROR logical_and_expression
		{ $$ = &Node{Kind: KindLogOr, Children: []*Node{$1, $3}} }
	;

ternary_expression
	: logical_or_expression                  { $$ = $1 }
	| logical_or_expression QUESTION comma_expr ':' ternary_expression
		{ $$ = &Node{Kind: KindTernary, Children: []*Node{$1, $3, $5}} }
	;

expression
	: ternary_expression                     { $$ = $1 }
	| unary_expr '=' expression
		{ $$ = &Node{Kind: KindAssign, Children: []*Node{$1, $3}} }
	| unary_expr assignop expression
		{ $$ = &Node{Kind: KindCompoundAssign, Op: $2, Children: []*Node{$1, $3}} }
	;

assignop
	: PLUSEQ   { $$ = "+" }
	| MINUSEQ  { $$ = "-" }
	| STAREQ   { $$ = "*" }
	| DIVEQ    { $$ = "/" }
	| MODEQ    { $$ = "%" }
	| ANDEQ    { $$ = "&" }
	| OREQ     { $$ = "|" }
	| XOREQ    { $$ = "^" }
	| SHLEQ    { $$ = "<<" }
	| SHREQ    { $$ = ">>" }
	;

comma_expr
	: expression                             { $$ = $1 }
	| comma_expr ',' expression
		{ $$ = &Node{Kind: KindCommaExpr, Children: []*Node{$1, $3}} }
	;

/* ── Type names (C11 §6.7.7): casts, sizeof, compound literals, va_arg ── */
type_name
	: type_name_base                         { $$ = &TypeName{Base: $1} }
	| type_name_base abstract_declarator     { $$ = $2.withBase($1) }
	;

type_name_base
	: type_specifier                         { $$ = $1 }
	| CONST type_specifier                   { $$ = $2 }
	| type_specifier CONST                   { $$ = $1 }
	| STRUCT '{' field_list '}'
		{ $$ = structCType(anonStructTag(yylex.(*lexer), $3, false)) }
	| UNION '{' field_list '}'
		{ $$ = structCType(anonStructTag(yylex.(*lexer), $3, true)) }
	;

abstract_declarator
	: gd_pointer                             { $$ = &TypeName{Ptr: $1} }
	| gd_pointer abstract_array              { $$ = $2; $$.Ptr = $1 }
	| abstract_array                         { $$ = $1 }
	/* Pointer to function: "T (*)(params)" / "T *(*)(params)" */
	| '(' gd_pointer ')' '(' fp_param_types ')'
		{ $$ = &TypeName{Outer: $2, IsFunc: true, Params: $5} }
	| gd_pointer '(' gd_pointer ')' '(' fp_param_types ')'
		{ $$ = &TypeName{Ptr: $1, Outer: $3, IsFunc: true, Params: $6} }
	;

abstract_array
	: '[' ']'                                { $$ = &TypeName{Dims: []int{0}} }
	| '[' const_int_expr ']'                 { $$ = &TypeName{Dims: []int{$2}, Sized: true} }
	| abstract_array '[' const_int_expr ']'  { $$ = $1; $$.Dims = append($$.Dims, $3) }
	;

/* Member names live in their own namespace: a typedef name is a valid one. */
member_name
	: ID        { $$ = $1 }
	| TYPENAME  { $$ = $1 }
	;

generic_assoc_list
	: generic_assoc                           { $$ = []*Node{$1} }
	| generic_assoc_list ',' generic_assoc    { $$ = append($1, $3) }
	;

generic_assoc
	: type_specifier ':' assign_expr
		{ $$ = &Node{Kind: KindGenericAssoc, Type: $1.Kind, StructTag: $1.Tag, Children: []*Node{$3}} }
	| DEFAULT ':' assign_expr
		{ $$ = &Node{Kind: KindGenericAssoc, Name: "default", Children: []*Node{$3}} }
	;

args
	: arg_list { $$ = $1 }
	| /* empty */ { $$ = nil }
	;

arg_list
	: arg_list ',' expression
		{ $$ = append($1, $3) }
	| expression
		{ $$ = []*Node{$1} }
	;

struct_declaration
	: STRUCT ID '{' field_list '}' ';'
		{ $$ = []*Node{{Kind: KindStructDef, Name: $2, Children: $4}} }
	| STRUCT ATTR_PACKED ID '{' field_list '}' ';'
		{ $$ = []*Node{{Kind: KindStructDef, Name: $3, Children: $5, IsPacked: true}} }
	| STRUCT ID ATTR_PACKED '{' field_list '}' ';'
		{ $$ = []*Node{{Kind: KindStructDef, Name: $2, Children: $5, IsPacked: true}} }
	| STRUCT ID '{' field_list '}' ATTR_PACKED ';'
		{ $$ = []*Node{{Kind: KindStructDef, Name: $2, Children: $4, IsPacked: true}} }
	| STRUCT ATTR_ALIGNED ID '{' field_list '}' ';'
		{ $$ = []*Node{{Kind: KindStructDef, Name: $3, Children: $5}} }
	| STRUCT ID ATTR_ALIGNED '{' field_list '}' ';'
		{ $$ = []*Node{{Kind: KindStructDef, Name: $2, Children: $5}} }
	;

union_declaration
	: UNION ID '{' field_list '}' ';'
		{ $$ = []*Node{{Kind: KindStructDef, Name: $2, Children: $4, IsUnion: true}} }
	| UNION ATTR_PACKED ID '{' field_list '}' ';'
		{ $$ = []*Node{{Kind: KindStructDef, Name: $3, Children: $5, IsUnion: true, IsPacked: true}} }
	| UNION ID ATTR_PACKED '{' field_list '}' ';'
		{ $$ = []*Node{{Kind: KindStructDef, Name: $2, Children: $5, IsUnion: true, IsPacked: true}} }
	| UNION ID '{' field_list '}' ATTR_PACKED ';'
		{ $$ = []*Node{{Kind: KindStructDef, Name: $2, Children: $4, IsUnion: true, IsPacked: true}} }
	;

enum_declaration
	: ENUM '{' enum_list '}' ';'
		{ $$ = $3 }
	| ENUM ID '{' enum_list '}' ';'
		{ $$ = $4 }
	;

enum_list
	: enum_list ',' enum_member
		{ $$ = append($1, $3) }
	| enum_list ','
		{ $$ = $1 }
	| enum_member
		{ $$ = []*Node{$1} }
	;

enum_member
	: ID
		{
			val := yylex.(*lexer).enumAutoVal
			yylex.(*lexer).registerEnumConst($1, val)
			yylex.(*lexer).enumAutoVal++
			$$ = &Node{Kind: KindVarDecl, Type: TypeInt, Name: $1, Val: val, IsConst: true}
		}
	| ID '=' const_int_expr
		{
			yylex.(*lexer).registerEnumConst($1, $3)
			yylex.(*lexer).enumAutoVal = $3 + 1
			$$ = &Node{Kind: KindVarDecl, Type: TypeInt, Name: $1, Val: $3, IsConst: true}
		}
	;

typedef_declaration
	: TYPEDEF type_specifier ID ';'
		{
			yylex.(*lexer).registerTypedef($3, $2)
			$$ = nil
		}
	| TYPEDEF type_specifier TYPENAME ';'
		{
			yylex.(*lexer).registerTypedef($3, $2)
			$$ = nil
		}
	| TYPEDEF type_specifier '*' ID ';'
		{
			yylex.(*lexer).registerTypedef($4, ptrCType($2))
			$$ = nil
		}
	| TYPEDEF type_specifier '*' TYPENAME ';'
		{
			yylex.(*lexer).registerTypedef($4, ptrCType($2))
			$$ = nil
		}
	| TYPEDEF type_specifier '*' '*' ID ';'
		{
			yylex.(*lexer).registerTypedef($5, ptrCType(ptrCType($2)))
			$$ = nil
		}
	| TYPEDEF type_specifier '*' '*' TYPENAME ';'
		{
			yylex.(*lexer).registerTypedef($5, ptrCType(ptrCType($2)))
			$$ = nil
		}
	| TYPEDEF CONST type_specifier ID ';'
		{
			yylex.(*lexer).registerTypedef($4, $3)
			$$ = nil
		}
	| TYPEDEF CONST type_specifier TYPENAME ';'
		{
			yylex.(*lexer).registerTypedef($4, $3)
			$$ = nil
		}
	| TYPEDEF CONST type_specifier '*' ID ';'
		{
			yylex.(*lexer).registerTypedef($5, ptrCType($3))
			$$ = nil
		}
	| TYPEDEF CONST type_specifier '*' TYPENAME ';'
		{
			yylex.(*lexer).registerTypedef($5, ptrCType($3))
			$$ = nil
		}
	| TYPEDEF CONST type_specifier '*' '*' ID ';'
		{
			yylex.(*lexer).registerTypedef($6, ptrCType(ptrCType($3)))
			$$ = nil
		}
	| TYPEDEF CONST type_specifier '*' '*' TYPENAME ';'
		{
			yylex.(*lexer).registerTypedef($6, ptrCType(ptrCType($3)))
			$$ = nil
		}
	| TYPEDEF STRUCT ID ID ';'
		{
			yylex.(*lexer).registerTypedef($4, structCType($3))
			$$ = nil
		}
	| TYPEDEF STRUCT ID TYPENAME ';'
		{
			yylex.(*lexer).registerTypedef($4, structCType($3))
			$$ = nil
		}
	| TYPEDEF STRUCT ID '*' ID ';'
		{
			yylex.(*lexer).registerTypedef($5, ptrCType(structCType($3)))
			$$ = nil
		}
	| TYPEDEF STRUCT ID '*' TYPENAME ';'
		{
			yylex.(*lexer).registerTypedef($5, ptrCType(structCType($3)))
			$$ = nil
		}
	/* typedef SomeUnknownId NewName; — source type is a forward/opaque ID */
	| TYPEDEF ID ID ';'
		{
			yylex.(*lexer).registerTypedef($3, leafCType(TypeVoid))
			$$ = nil
		}
	| TYPEDEF ID TYPENAME ';'
		{
			/* re-typedef: new name is already known; treat as no-op */
			$$ = nil
		}
	| TYPEDEF ID '*' ID ';'
		{
			yylex.(*lexer).registerTypedef($4, ptrCType(leafCType(TypeVoid)))
			$$ = nil
		}
	| TYPEDEF type_specifier '(' '*' ID ')' '(' fp_param_types ')' ';'
		{
			yylex.(*lexer).registerTypedef($5, funcPtrCType($2, $8))
			$$ = nil
		}
	/* Parenthesized function-type typedef: typedef T (name)(params); — redundant
	   parens around the name, no leading star (musl's stdio.h cookie-I/O typedefs). */
	| TYPEDEF type_specifier '(' ID ')' '(' fp_param_types ')' ';'
		{
			yylex.(*lexer).registerTypedef($4, funcTypeCType($2, $7))
			$$ = nil
		}
	/* typedef of function pointer with pointer return type: typedef T *(*name)(params); */
	| TYPEDEF type_specifier '*' '(' '*' ID ')' '(' fp_param_types ')' ';'
		{
			yylex.(*lexer).registerTypedef($6, funcPtrCType(ptrCType($2), $9))
			$$ = nil
		}
	/* typedef of function pointer with const pointer return: typedef const T *(*name)(params); */
	| TYPEDEF CONST type_specifier '*' '(' '*' ID ')' '(' fp_param_types ')' ';'
		{
			yylex.(*lexer).registerTypedef($7, funcPtrCType(ptrCType($3), $10))
			$$ = nil
		}
	/* typedef of function pointer with const non-pointer return: typedef const T (*name)(params); */
	| TYPEDEF CONST type_specifier '(' '*' ID ')' '(' fp_param_types ')' ';'
		{
			yylex.(*lexer).registerTypedef($6, funcPtrCType($3, $9))
			$$ = nil
		}
	/* typedef of function type (not pointer): typedef int name(params); */
	/* IsFuncType=true marks it as a function type (not pointer-to-function), so that
	   `wctomb_f name;` is treated as a function prototype, not a variable. */
	| TYPEDEF type_specifier ID '(' fp_param_types ')' ';'
		{
			yylex.(*lexer).registerTypedef($3, funcTypeCType($2, $5))
			$$ = nil
		}
	/* typedef of anonymous struct/union: typedef struct { ... } Name; */
	| TYPEDEF STRUCT '{' field_list '}' ID ';'
		{
			tag := yylex.(*lexer).nextAnon()
			sd := &Node{Kind: KindStructDef, Name: tag, Children: $4}
			yylex.(*lexer).registerTypedef($6, structCType(tag))
			$$ = []*Node{sd}
		}
	/* typedef struct { ... } name[N]; — struct-array typedef (e.g. sigjmp_buf[1]) */
	| TYPEDEF STRUCT '{' field_list '}' ID '[' const_int_expr ']' ';'
		{
			tag := yylex.(*lexer).nextAnon()
			sd := &Node{Kind: KindStructDef, Name: tag, Children: $4}
			yylex.(*lexer).registerTypedef($6, structCType(tag))
			$$ = []*Node{sd}
		}
	| TYPEDEF STRUCT ATTR_PACKED '{' field_list '}' ID ';'
		{
			tag := yylex.(*lexer).nextAnon()
			sd := &Node{Kind: KindStructDef, Name: tag, Children: $5, IsPacked: true}
			yylex.(*lexer).registerTypedef($7, structCType(tag))
			$$ = []*Node{sd}
		}
	| TYPEDEF STRUCT '{' field_list '}' ATTR_PACKED ID ';'
		{
			tag := yylex.(*lexer).nextAnon()
			sd := &Node{Kind: KindStructDef, Name: tag, Children: $4, IsPacked: true}
			yylex.(*lexer).registerTypedef($7, structCType(tag))
			$$ = []*Node{sd}
		}
	| TYPEDEF UNION '{' field_list '}' ID ';'
		{
			tag := yylex.(*lexer).nextAnon()
			sd := &Node{Kind: KindStructDef, Name: tag, Children: $4, IsUnion: true}
			yylex.(*lexer).registerTypedef($6, structCType(tag))
			$$ = []*Node{sd}
		}
	| TYPEDEF UNION ATTR_PACKED '{' field_list '}' ID ';'
		{
			tag := yylex.(*lexer).nextAnon()
			sd := &Node{Kind: KindStructDef, Name: tag, Children: $5, IsUnion: true, IsPacked: true}
			yylex.(*lexer).registerTypedef($7, structCType(tag))
			$$ = []*Node{sd}
		}
	| TYPEDEF UNION '{' field_list '}' ATTR_PACKED ID ';'
		{
			tag := yylex.(*lexer).nextAnon()
			sd := &Node{Kind: KindStructDef, Name: tag, Children: $4, IsUnion: true, IsPacked: true}
			yylex.(*lexer).registerTypedef($7, structCType(tag))
			$$ = []*Node{sd}
		}
	/* typedef of named struct/union defining the struct inline: typedef struct Tag { ... } Name; */
	| TYPEDEF STRUCT ID '{' field_list '}' ID ';'
		{
			sd := &Node{Kind: KindStructDef, Name: $3, Children: $5}
			yylex.(*lexer).registerTypedef($7, structCType($3))
			$$ = []*Node{sd}
		}
	| TYPEDEF STRUCT ATTR_PACKED ID '{' field_list '}' ID ';'
		{
			sd := &Node{Kind: KindStructDef, Name: $4, Children: $6, IsPacked: true}
			yylex.(*lexer).registerTypedef($8, structCType($4))
			$$ = []*Node{sd}
		}
	| TYPEDEF STRUCT ID ATTR_PACKED '{' field_list '}' ID ';'
		{
			sd := &Node{Kind: KindStructDef, Name: $3, Children: $6, IsPacked: true}
			yylex.(*lexer).registerTypedef($8, structCType($3))
			$$ = []*Node{sd}
		}
	| TYPEDEF STRUCT ID '{' field_list '}' ATTR_PACKED ID ';'
		{
			sd := &Node{Kind: KindStructDef, Name: $3, Children: $5, IsPacked: true}
			yylex.(*lexer).registerTypedef($8, structCType($3))
			$$ = []*Node{sd}
		}
	| TYPEDEF UNION ID '{' field_list '}' ID ';'
		{
			sd := &Node{Kind: KindStructDef, Name: $3, Children: $5, IsUnion: true}
			yylex.(*lexer).registerTypedef($7, structCType($3))
			$$ = []*Node{sd}
		}
	| TYPEDEF UNION ATTR_PACKED ID '{' field_list '}' ID ';'
		{
			sd := &Node{Kind: KindStructDef, Name: $4, Children: $6, IsUnion: true, IsPacked: true}
			yylex.(*lexer).registerTypedef($8, structCType($4))
			$$ = []*Node{sd}
		}
	| TYPEDEF UNION ID ATTR_PACKED '{' field_list '}' ID ';'
		{
			sd := &Node{Kind: KindStructDef, Name: $3, Children: $6, IsUnion: true, IsPacked: true}
			yylex.(*lexer).registerTypedef($8, structCType($3))
			$$ = []*Node{sd}
		}
	| TYPEDEF UNION ID '{' field_list '}' ATTR_PACKED ID ';'
		{
			sd := &Node{Kind: KindStructDef, Name: $3, Children: $5, IsUnion: true, IsPacked: true}
			yylex.(*lexer).registerTypedef($8, structCType($3))
			$$ = []*Node{sd}
		}
	| TYPEDEF STRUCT ID '{' field_list '}' ';'
		{
			sd := &Node{Kind: KindStructDef, Name: $3, Children: $5}
			$$ = []*Node{sd}
		}
	| TYPEDEF STRUCT ATTR_PACKED ID '{' field_list '}' ';'
		{
			sd := &Node{Kind: KindStructDef, Name: $4, Children: $6, IsPacked: true}
			$$ = []*Node{sd}
		}
	| TYPEDEF STRUCT ID ATTR_PACKED '{' field_list '}' ';'
		{
			sd := &Node{Kind: KindStructDef, Name: $3, Children: $6, IsPacked: true}
			$$ = []*Node{sd}
		}
	| TYPEDEF STRUCT ID '{' field_list '}' ATTR_PACKED ';'
		{
			sd := &Node{Kind: KindStructDef, Name: $3, Children: $5, IsPacked: true}
			$$ = []*Node{sd}
		}
	| TYPEDEF UNION ID '{' field_list '}' ';'
		{
			sd := &Node{Kind: KindStructDef, Name: $3, Children: $5, IsUnion: true}
			$$ = []*Node{sd}
		}
	| TYPEDEF UNION ATTR_PACKED ID '{' field_list '}' ';'
		{
			sd := &Node{Kind: KindStructDef, Name: $4, Children: $6, IsUnion: true, IsPacked: true}
			$$ = []*Node{sd}
		}
	| TYPEDEF UNION ID ATTR_PACKED '{' field_list '}' ';'
		{
			sd := &Node{Kind: KindStructDef, Name: $3, Children: $6, IsUnion: true, IsPacked: true}
			$$ = []*Node{sd}
		}
	| TYPEDEF UNION ID '{' field_list '}' ATTR_PACKED ';'
		{
			sd := &Node{Kind: KindStructDef, Name: $3, Children: $5, IsUnion: true, IsPacked: true}
			$$ = []*Node{sd}
		}
	| TYPEDEF ENUM ID '{' enum_list '}' ID ';'
		{ yylex.(*lexer).registerTypedef($7, leafCType(TypeInt)); $$ = $5 }
	| TYPEDEF ENUM '{' enum_list '}' ID ';'
		{ yylex.(*lexer).registerTypedef($6, leafCType(TypeInt)); $$ = $4 }
	/* typedef T Name[N]; — array typedef (e.g. typedef long long __jmp_buf[22]) */
	| TYPEDEF type_specifier ID '[' const_int_expr ']' ';'
		{ yylex.(*lexer).registerTypedef($3, ptrCType($2)); $$ = nil }
	| TYPEDEF type_specifier TYPENAME '[' const_int_expr ']' ';'
		{ yylex.(*lexer).registerTypedef($3, ptrCType($2)); $$ = nil }
	/* typedef struct Tag Name[N]; — struct array typedef (e.g. typedef struct __jmp_buf_tag jmp_buf[1]) */
	| TYPEDEF STRUCT ID ID '[' const_int_expr ']' ';'
		{ yylex.(*lexer).registerTypedef($4, ptrCType(structCType($3))); $$ = nil }
	| TYPEDEF STRUCT ID TYPENAME '[' const_int_expr ']' ';'
		{ yylex.(*lexer).registerTypedef($4, ptrCType(structCType($3))); $$ = nil }
	;

/* local_fun_proto matches function prototypes inside function bodies.
   These are always ignored (block_item_list produces $1), so we don't
   need semantic values.  Uses its own param rules to support both named
   and unnamed parameters without conflicting with the global params rule. */
local_fun_proto
	: ID '(' local_params ')'
		{ $$ = $1 }
	| gd_pointer ID '(' local_params ')'
		{ $$ = $2 }
	| gd_pointer CONST ID '(' local_params ')'
		{ $$ = $3 }
	| '(' ID ')' '(' local_params ')'
		{ $$ = $2 }
	;

local_params
	: local_param_list
	| local_param_list ',' ELLIPSIS
	| /* empty */
	;

local_param_list
	: local_param_list ',' local_param
	| local_param
	;

local_param
	: type_specifier
	| type_specifier ID
	| type_specifier '*'
	| type_specifier '*' ID
	| type_specifier '*' '*'
	| type_specifier '*' '*' ID
	| type_specifier '*' CONST
	| type_specifier '*' CONST ID
	| type_specifier CONST '*'
	| type_specifier CONST '*' ID
	| STRUCT ID
	| STRUCT ID ID
	| STRUCT ID '*'
	| STRUCT ID '*' ID
	| STRUCT ID '*' '*'
	| STRUCT ID '*' '*' ID
	| CONST type_specifier
	| CONST type_specifier ID
	| CONST type_specifier '*'
	| CONST type_specifier '*' ID
	| CONST type_specifier '*' CONST
	| CONST type_specifier '*' CONST ID
	| CONST STRUCT ID '*'
	| CONST STRUCT ID '*' ID
	| CONST STRUCT ID '*' '*'
	| CONST STRUCT ID '*' '*' ID
	| CONST STRUCT ID ID
	| type_specifier '(' '*' ID ')' '(' fp_param_types ')'
	| type_specifier '(' '*' ')' '(' fp_param_types ')'
	;

fp_param_types
	: fp_param_type_list { $$ = $1 }
	| /* empty */        { $$ = nil }
	;

fp_param_type_list
	: fp_param_type_list ',' fp_param_type
		{ $$ = append($1, $3) }
	| fp_param_type_list ',' ELLIPSIS
		{ $$ = append($1, &Node{Kind: KindParam, Type: TypeVoid, Name: "..."}) }
	| fp_param_type
		{ $$ = []*Node{$1} }
	;

fp_param_type
	: type_specifier           { $$ = ctNode(KindParam, $1, "") }
	| type_specifier '*'       { n := &Node{Kind: KindParam, Type: TypePtr}; n.Pointee = $1; $$ = n }
	| type_specifier ID        { $$ = ctNode(KindParam, $1, $2) }
	| type_specifier '*' ID    { n := &Node{Kind: KindParam, Type: TypePtr, Name: $3}; n.Pointee = $1; $$ = n }
	| STRUCT ID '*'            { n := &Node{Kind: KindParam, Type: TypePtr}; n.Pointee = structCType($2); $$ = n }
	| STRUCT ID '*' ID         { n := &Node{Kind: KindParam, Type: TypePtr, Name: $4}; n.Pointee = structCType($2); $$ = n }
	| STRUCT ID '*' '*'        { n := &Node{Kind: KindParam, Type: TypePtr}; n.Pointee = ptrCType(structCType($2)); $$ = n }
	| STRUCT ID '*' '*' ID     { n := &Node{Kind: KindParam, Type: TypePtr, Name: $5}; n.Pointee = ptrCType(structCType($2)); $$ = n }
	| STRUCT ID '*' '*' '*'    { n := &Node{Kind: KindParam, Type: TypePtr}; n.Pointee = ptrCType(ptrCType(structCType($2))); $$ = n }
	| STRUCT ID '*' '*' '*' ID { n := &Node{Kind: KindParam, Type: TypePtr, Name: $6}; n.Pointee = ptrCType(ptrCType(structCType($2))); $$ = n }
	| CONST type_specifier '*' { n := &Node{Kind: KindParam, Type: TypePtr}; n.Pointee = $2; $$ = n }
	| CONST type_specifier '*' ID { n := &Node{Kind: KindParam, Type: TypePtr, Name: $4}; n.Pointee = $2; $$ = n }
	| type_specifier CONST '*'    { n := &Node{Kind: KindParam, Type: TypePtr}; n.Pointee = $1; $$ = n }
	| type_specifier CONST '*' ID { n := &Node{Kind: KindParam, Type: TypePtr, Name: $4}; n.Pointee = $1; $$ = n }
	| type_specifier '[' const_int_expr ']' { $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: "", ElemType: $1.Kind, StructTag: $1.Tag, Val: $3} }
	| type_specifier '[' ']'   { $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: "", ElemType: $1.Kind, StructTag: $1.Tag} }
	| CONST type_specifier ID  { $$ = ctNode(KindParam, $2, $3) }
	| CONST type_specifier     { $$ = ctNode(KindParam, $2, "") }
	| CONST STRUCT ID '*'        { n := &Node{Kind: KindParam, Type: TypePtr}; n.Pointee = structCType($3); $$ = n }
	| CONST STRUCT ID '*' ID     { n := &Node{Kind: KindParam, Type: TypePtr, Name: $5}; n.Pointee = structCType($3); $$ = n }
	| CONST STRUCT ID '*' '*'    { n := &Node{Kind: KindParam, Type: TypePtr}; n.Pointee = ptrCType(structCType($3)); $$ = n }
	| CONST STRUCT ID '*' '*' ID { n := &Node{Kind: KindParam, Type: TypePtr, Name: $6}; n.Pointee = ptrCType(structCType($3)); $$ = n }
	| CONST STRUCT ID '[' const_int_expr ']' { $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: "", ElemType: TypeStruct, ElemPointee: structCType($3), Val: $5} }
	| CONST STRUCT ID '[' ']'    { $$ = &Node{Kind: KindParam, Type: TypeIntArray, Name: "", ElemType: TypeStruct, ElemPointee: structCType($3)} }
	/* double-pointer params: T **, T **name, const T **, T const **, const T * const * */
	| type_specifier '*' '*'       { n := &Node{Kind: KindParam, Type: TypePtr}; n.Pointee = ptrCType($1); $$ = n }
	| type_specifier '*' '*' ID    { n := &Node{Kind: KindParam, Type: TypePtr, Name: $4}; n.Pointee = ptrCType($1); $$ = n }
	| CONST type_specifier '*' '*' { n := &Node{Kind: KindParam, Type: TypePtr}; n.Pointee = ptrCType($2); $$ = n }
	| CONST type_specifier '*' '*' ID { n := &Node{Kind: KindParam, Type: TypePtr, Name: $5}; n.Pointee = ptrCType($2); $$ = n }
	| type_specifier CONST '*' '*'    { n := &Node{Kind: KindParam, Type: TypePtr}; n.Pointee = ptrCType($1); $$ = n }
	| type_specifier CONST '*' '*' ID { n := &Node{Kind: KindParam, Type: TypePtr, Name: $5}; n.Pointee = ptrCType($1); $$ = n }
	/* const T * const * [name] — pointer to const pointer to const T */
	| CONST type_specifier '*' CONST '*'    { n := &Node{Kind: KindParam, Type: TypePtr}; n.Pointee = ptrCType($2); $$ = n }
	| CONST type_specifier '*' CONST '*' ID { n := &Node{Kind: KindParam, Type: TypePtr, Name: $6}; n.Pointee = ptrCType($2); $$ = n }
	| type_specifier '*' CONST '*'          { n := &Node{Kind: KindParam, Type: TypePtr}; n.Pointee = ptrCType($1); $$ = n }
	| type_specifier '*' CONST '*' ID       { n := &Node{Kind: KindParam, Type: TypePtr, Name: $5}; n.Pointee = ptrCType($1); $$ = n }
	/* enum parameter types: enum xdr_op or enum xdr_op name */
	| ENUM ID      { $$ = &Node{Kind: KindParam, Type: TypeInt, Name: ""} }
	| ENUM ID ID   { $$ = &Node{Kind: KindParam, Type: TypeInt, Name: $3} }
	/* unregistered-typedef fallbacks: handles types not yet seen by the lexer */
	| ID '*'       { n := &Node{Kind: KindParam, Type: TypePtr, Name: ""}; n.Pointee = leafCType(TypeVoid); $$ = n }
	| ID '*' ID    { n := &Node{Kind: KindParam, Type: TypePtr, Name: $3}; n.Pointee = leafCType(TypeVoid); $$ = n }
	;

field_list
	: field_list field
		{ $$ = append($1, $2...) }
	| field
		{ $$ = $1 }
	| field_list STATIC_ASSERT '(' const_int_expr ',' STRING_LIT ')' ';'
		{
			if $4 == 0 {
				yylex.(*lexer).Error(fmt.Sprintf("_Static_assert failed: %s", $6))
			}
			$$ = $1
		}
	| field_list STATIC_ASSERT '(' const_int_expr ')' ';'
		{
			if $4 == 0 {
				yylex.(*lexer).Error("_Static_assert failed")
			}
			$$ = $1
		}
	| STATIC_ASSERT '(' const_int_expr ',' STRING_LIT ')' ';'
		{
			if $3 == 0 {
				yylex.(*lexer).Error(fmt.Sprintf("_Static_assert failed: %s", $5))
			}
			$$ = nil
		}
	;

field
	: type_specifier ID ';'
		{ $$ = []*Node{ctNode(KindVarDecl, $1, $2)} }
	/* _Alignas(N) struct field — scalar */
	| ALIGNAS_SPEC type_specifier ID ';'
		{ n := ctNode(KindVarDecl, $2, $3); n.Align = $1; $$ = []*Node{n} }
	/* _Alignas(N) struct field — scalar array */
	| ALIGNAS_SPEC type_specifier ID '[' const_int_expr ']' ';'
		{ $$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeIntArray, Name: $3, Val: $5, ElemType: $2.Kind, ElemPointee: arrayElemPtee($2), StructTag: $2.Tag, Align: $1}} }
	| type_specifier id_list ';'
		{ $$ = makeMultiDecl($1, $2) }
	| type_specifier ID ':' const_int_expr ';'
		{ n := ctNode(KindVarDecl, $1, $2); n.BitWidth = $4; $$ = []*Node{n} }
	/* Anonymous bit-field: consumes bits (or, zero-width, closes the storage
	   unit) without declaring a member. Width is a full constant expression —
	   musl's alltypes.h uses `int :8*(sizeof(T)-sizeof(long))*(A==B);`.
	   BitWidth == -1 encodes the zero-width form (0 would read as "not a
	   bit-field" downstream). */
	| type_specifier ':' const_int_expr ';'
		{ n := ctNode(KindVarDecl, $1, ""); n.BitWidth = $3; if $3 == 0 { n.BitWidth = -1 }; $$ = []*Node{n} }
	| type_specifier ID '[' const_int_expr ']' ';'
		{ $$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeIntArray, Name: $2, Val: $4, ElemType: $1.Kind, ElemPointee: arrayElemPtee($1), StructTag: $1.Tag}} }
	| type_specifier ID '[' const_int_expr ']' '[' const_int_expr ']' ';'
		{ $$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeIntArray, Name: $2, Val: $4, ElemType: $1.Kind, ElemPointee: arrayElemPtee($1), StructTag: $1.Tag, Dim2: $7}} }
	| type_specifier ID '[' ']' ';'
		{ $$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeIntArray, Name: $2, Val: -1, ElemType: $1.Kind, ElemPointee: arrayElemPtee($1), StructTag: $1.Tag}} }
	| type_specifier '*' ID ';'
		{ n := &Node{Kind: KindVarDecl, Type: TypePtr, Name: $3}; n.Pointee = $1; $$ = []*Node{n} }
	| type_specifier '*' ID ',' ptr_id_list ';'
		{ n := &Node{Kind: KindVarDecl, Type: TypePtr, Name: $3}; n.Pointee = $1; $$ = append([]*Node{n}, makePtrFields($1, $5)...) }
	| type_specifier '*' '*' ID ';'
		{ n := &Node{Kind: KindVarDecl, Type: TypePtr, Name: $4}; n.Pointee = ptrCType($1); $$ = []*Node{n} }
	| type_specifier '*' ID '[' const_int_expr ']' ';'
		{ $$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeIntArray, Name: $3, Val: $5, ElemType: TypePtr, ElemPointee: $1}} }
	| type_specifier '*' ID '[' const_int_expr ']' '[' const_int_expr ']' ';'
		{ $$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeIntArray, Name: $3, Val: $5, ElemType: TypePtr, ElemPointee: $1, Dim2: $8}} }
	| STRUCT ID '*' ID '[' const_int_expr ']' ';'
		{ $$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeIntArray, Name: $4, Val: $6, ElemType: TypePtr, ElemPointee: structCType($2)}} }
	| CONST type_specifier ID ';'
		{ $$ = []*Node{ctNode(KindVarDecl, $2, $3)} }
	| CONST type_specifier '*' ID ';'
		{ n := &Node{Kind: KindVarDecl, Type: TypePtr, Name: $4}; n.Pointee = $2; $$ = []*Node{n} }
	| CONST type_specifier '*' ID ',' ptr_id_list ';'
		{ n := &Node{Kind: KindVarDecl, Type: TypePtr, Name: $4}; n.Pointee = $2; $$ = append([]*Node{n}, makePtrFields($2, $6)...) }
	| CONST type_specifier '*' '*' ID ';'
		{ n := &Node{Kind: KindVarDecl, Type: TypePtr, Name: $5}; n.Pointee = ptrCType($2); $$ = []*Node{n} }
	| CONST type_specifier '*' ID '[' const_int_expr ']' ';'
		{ $$ = []*Node{{Kind: KindVarDecl, Type: TypeIntArray, Name: $4, Val: $6, ElemType: TypePtr, ElemPointee: $2}} }
	| CONST type_specifier '*' ID '[' ']' ';'
		{ $$ = []*Node{{Kind: KindVarDecl, Type: TypeIntArray, Name: $4, Val: -1, ElemType: TypePtr, ElemPointee: $2}} }
	| CONST type_specifier ID '[' const_int_expr ']' ';'
		{ $$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeIntArray, Name: $3, Val: $5, ElemType: $2.Kind, ElemPointee: arrayElemPtee($2), StructTag: $2.Tag}} }
	| type_specifier '(' '*' ID ')' '(' fp_param_types ')' ';'
		{ $$ = []*Node{funcPtrNode(KindVarDecl, $4, $1, $7)} }
	| type_specifier '*' '(' '*' ID ')' '(' fp_param_types ')' ';'
		{ $$ = []*Node{funcPtrNode(KindVarDecl, $5, ptrCType($1), $8)} }
	/* Function pointer field returning const pointer: const T *(*name)(params); */
	| CONST type_specifier '*' '(' '*' ID ')' '(' fp_param_types ')' ';'
		{ $$ = []*Node{funcPtrNode(KindVarDecl, $6, ptrCType($2), $9)} }
	| type_specifier '(' '*' ID '[' const_int_expr ']' ')' '(' fp_param_types ')' ';'
		{ $$ = []*Node{funcPtrNode(KindVarDecl, $4, $1, $10)} }
	| STRUCT ID '*' ID ';'
		{ n := &Node{Kind: KindVarDecl, Type: TypePtr, Name: $4}; n.Pointee = structCType($2); $$ = []*Node{n} }
	| STRUCT ID '*' ID ',' ptr_id_list ';'
		{ n := &Node{Kind: KindVarDecl, Type: TypePtr, Name: $4}; n.Pointee = structCType($2); $$ = append([]*Node{n}, makePtrFields(structCType($2), $6)...) }
	| STRUCT ID '*' CONST '*' ID ';'
		{ n := &Node{Kind: KindVarDecl, Type: TypePtr, Name: $6}; n.Pointee = ptrCType(structCType($2)); $$ = []*Node{n} }
	| STRUCT ID '*' '*' ID ';'
		{ n := &Node{Kind: KindVarDecl, Type: TypePtr, Name: $5}; n.Pointee = ptrCType(structCType($2)); $$ = []*Node{n} }
	| STRUCT ID ID ';'
		{ $$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeStruct, Name: $3, StructTag: $2}} }
	| STRUCT ID ID '[' const_int_expr ']' ';'
		{ $$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeIntArray, Name: $3, Val: $5, ElemType: TypeStruct, ElemPointee: structCType($2), StructTag: $2}} }
	| UNION ID ID ';'
		{ $$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeStruct, Name: $3, StructTag: $2}} }
	| UNION ID '*' ID ';'
		{ n := &Node{Kind: KindVarDecl, Type: TypePtr, Name: $4}; n.Pointee = structCType($2); $$ = []*Node{n} }
	| STRUCT '{' field_list '}' ';'
		{
			tag := yylex.(*lexer).nextAnon()
			$$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeStruct, Name: "", StructTag: tag, Children: $3}}
		}
	| UNION '{' field_list '}' ';'
		{
			tag := yylex.(*lexer).nextAnon()
			$$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeStruct, Name: "", StructTag: tag, Children: $3, IsUnion: true}}
		}
	| UNION '{' field_list '}' ID ';'
		{
			tag := yylex.(*lexer).nextAnon()
			$$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeStruct, Name: $5, StructTag: tag, Children: $3, IsUnion: true}}
		}
	| STRUCT '{' field_list '}' ID ';'
		{
			tag := yylex.(*lexer).nextAnon()
			$$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeStruct, Name: $5, StructTag: tag, Children: $3}}
		}
	| STRUCT ID '{' field_list '}' ';'
		{
			tag := yylex.(*lexer).nextAnon()
			$$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeStruct, Name: "", StructTag: tag, Children: $4}}
		}
	/* Named struct/union with named member: struct Tag { ... } name; (e.g. Lua's Node type) */
	| STRUCT ID '{' field_list '}' ID ';'
		{
			$$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeStruct, Name: $6, StructTag: $2, Children: $4}}
		}
	/* Named struct with pointer field: struct Tag { ... } *name; (e.g. XDR's x_ops) */
	| STRUCT ID '{' field_list '}' '*' ID ';'
		{
			sd := &Node{Kind: KindStructDef, Name: $2, Children: $4}
			n  := &Node{Kind: KindVarDecl, Type: TypePtr, Name: $7}; n.Pointee = structCType($2)
			$$ = []*Node{sd, n}
		}
	/* const struct Tag { ... } *name; */
	| CONST STRUCT ID '{' field_list '}' '*' ID ';'
		{
			sd := &Node{Kind: KindStructDef, Name: $3, Children: $5}
			n  := &Node{Kind: KindVarDecl, Type: TypePtr, Name: $8}; n.Pointee = structCType($3)
			$$ = []*Node{sd, n}
		}
	| UNION ID '{' field_list '}' ID ';'
		{
			$$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeStruct, Name: $6, StructTag: $2, Children: $4, IsUnion: true}}
		}
	| UNION ID '{' field_list '}' ';'
		{
			tag := yylex.(*lexer).nextAnon()
			$$ = []*Node{&Node{Kind: KindVarDecl, Type: TypeStruct, Name: "", StructTag: tag, Children: $4, IsUnion: true}}
		}
	/* Inline struct/union as array element type: "struct { ... } tab[N];" */
	| STRUCT '{' field_list '}' ID '[' const_int_expr ']' ';'
		{
			tag := yylex.(*lexer).nextAnon()
			sd := &Node{Kind: KindStructDef, Name: tag, Children: $3}
			f  := &Node{Kind: KindVarDecl, Type: TypeIntArray, Name: $5, Val: $7,
			            ElemType: TypeStruct, ElemPointee: structCType(tag), StructTag: tag}
			$$ = []*Node{sd, f}
		}
	| UNION '{' field_list '}' ID '[' const_int_expr ']' ';'
		{
			tag := yylex.(*lexer).nextAnon()
			sd := &Node{Kind: KindStructDef, Name: tag, Children: $3, IsUnion: true}
			f  := &Node{Kind: KindVarDecl, Type: TypeIntArray, Name: $5, Val: $7,
			            ElemType: TypeStruct, ElemPointee: structCType(tag), StructTag: tag}
			$$ = []*Node{sd, f}
		}
	| CONST type_specifier '(' '*' ID ')' '(' fp_param_types ')' ';'
		{ $$ = []*Node{funcPtrNode(KindVarDecl, $5, $2, $8)} }
	;

const_int_expr
	: const_int_ternary                       { $$ = $1 }
	;

const_int_ternary
	: const_int_or                                                        { $$ = $1 }
	| const_int_or QUESTION const_int_or ':' const_int_or                { if $1 != 0 { $$ = $3 } else { $$ = $5 } }
	;

const_int_or
	: const_int_and                           { $$ = $1 }
	| const_int_or OROR  const_int_and        { if $1 != 0 || $3 != 0 { $$ = 1 } else { $$ = 0 } }
	;

const_int_and
	: const_int_cmp                           { $$ = $1 }
	| const_int_and ANDAND const_int_cmp      { if $1 != 0 && $3 != 0 { $$ = 1 } else { $$ = 0 } }
	;

const_int_cmp
	: const_int_shift                         { $$ = $1 }
	| const_int_cmp EQ const_int_shift        { if $1 == $3 { $$ = 1 } else { $$ = 0 } }
	| const_int_cmp NE const_int_shift        { if $1 != $3 { $$ = 1 } else { $$ = 0 } }
	| const_int_cmp '<' const_int_shift       { if $1 < $3  { $$ = 1 } else { $$ = 0 } }
	| const_int_cmp '>' const_int_shift       { if $1 > $3  { $$ = 1 } else { $$ = 0 } }
	| const_int_cmp LE  const_int_shift       { if $1 <= $3 { $$ = 1 } else { $$ = 0 } }
	| const_int_cmp GE  const_int_shift       { if $1 >= $3 { $$ = 1 } else { $$ = 0 } }
	;

const_int_shift
	: const_int_add                           { $$ = $1 }
	| const_int_shift LSHIFT const_int_add    { $$ = $1 << $3 }
	| const_int_shift RSHIFT const_int_add    { $$ = $1 >> $3 }
	;

const_int_add
	: const_int_mul                           { $$ = $1 }
	| const_int_add '+' const_int_mul         { $$ = $1 + $3 }
	| const_int_add '-' const_int_mul         { $$ = $1 - $3 }
	;

const_int_mul
	: const_int_unary                         { $$ = $1 }
	| const_int_mul '*' const_int_unary       { $$ = $1 * $3 }
	| const_int_mul '/' const_int_unary       { if $3 != 0 { $$ = $1 / $3 } else { $$ = 0 } }
	| const_int_mul '%' const_int_unary       { if $3 != 0 { $$ = $1 % $3 } else { $$ = 0 } }
	;

const_int_unary
	: const_int_primary                       { $$ = $1 }
	| '-' const_int_primary                   { $$ = -$2 }
	| '!' const_int_primary                   { if $2 == 0 { $$ = 1 } else { $$ = 0 } }
	;

const_int_primary
	: NUM                                     { $$ = $1 }
	| '(' const_int_ternary ')'               { $$ = $2 }
	| '(' type_specifier ')' const_int_primary  { $$ = $4 /* cast: ignore type, value unchanged */ }
	| SIZEOF '(' STRING_LIT ')'               { $$ = strLitSize($3) }
	| SIZEOF '(' type_specifier ')'           { $$ = sizeofType($3) }
	| SIZEOF '(' type_specifier '*' ')'       { $$ = 8 }
	| SIZEOF '(' CONST type_specifier '*' ')' { $$ = 8 }
	| SIZEOF '(' type_specifier '[' NUM ']' ')'  { $$ = sizeofType($3) * $5 }
	| SIZEOF '(' ID ')'                       { $$ = 8 /* opaque sizeof(varname): assume 8 */ }
	| SIZEOF '(' ID '[' NUM ']' ')'           { $$ = 8 /* opaque sizeof(arr[i]): return element size */ }
	/* sizeof((arr)[0]) — parenthesized subscript, element size */
	| SIZEOF '(' '(' ID ')' '[' NUM ']' ')'   { $$ = 8 /* opaque sizeof((arr)[i]): assume element size 8 */ }
	/* sizeof((arr)[0]) with const_int_expr index */
	| SIZEOF '(' '(' ID ')' '[' const_int_expr ']' ')'  { $$ = 8 /* opaque: assume element size 8 */ }
	/* sizeof(a.b), sizeof(a.b.c) — struct field sizeof */
	| SIZEOF '(' ID '.' ID ')'                { $$ = 8 }
	| SIZEOF '(' ID '.' ID '.' ID ')'         { $$ = 8 }
	/* sizeof((a.b.c)) — parenthesized struct field */
	| SIZEOF '(' '(' ID '.' ID '.' ID ')' ')' { $$ = 8 }
	| SIZEOF '(' '(' ID '.' ID ')' ')'        { $$ = 8 }
	/* sizeof(((a.b.c))[i]) — subscript on parenthesized struct field */
	| SIZEOF '(' '(' '(' ID '.' ID '.' ID ')' ')' '[' const_int_expr ']' ')'  { $$ = 8 }
	| SIZEOF '(' '(' '(' ID '.' ID ')' ')' '[' const_int_expr ']' ')'         { $$ = 8 }
	| ALIGNOF '(' type_specifier ')'          { $$ = alignofType($3) }
	| ALIGNOF '(' type_specifier '*' ')'      { $$ = 8 }
	| ALIGNOF '(' STRUCT ID ')'               { $$ = 8 }
	| ID                                      { $$ = yylex.(*lexer).lookupConstInt($1) }
	| '&' ID                                  { $$ = constAddrOf($2) /* link-time address: opaque non-zero */ }
	| '&' TYPENAME                            { $$ = constAddrOf($2) /* link-time address of typedef'd object */ }
	/* offsetof-style patterns: &((T*)0)->field, used as compile-time offset computation.
	   Gaston cannot evaluate struct field offsets in const_int_expr context, so return 0
	   (a safe sentinel for "unknown offset"). sizeof(char[...]) clamps to dim>=1 anyway. */
	| '&' '(' '(' type_specifier '*' ')' NUM ')' ARROW ID { $$ = 0 }
	| '&' '(' '(' type_specifier '*' ')' NUM ')' '.' ID  { $$ = 0 }
	;

/* ═══════════════════════════════════════════════════════════════════════════
   Factored declaration grammar (Phase 2).
   These rules coexist with the old rules and will gradually replace them.
   Prefixed with gd_ to avoid name collisions during migration.
   ═══════════════════════════════════════════════════════════════════════════ */

declaration_specifiers
	/* ── bare type specifier (handles STRUCT ID, UNION ID, ENUM ID, TYPENAME,
	       and all basic C types via type_specifier) ── */
	: type_specifier
		{ $$ = &DeclSpec{BaseType: $1} }
	/* ── storage class + type specifier ── */
	| STATIC type_specifier
		{ $$ = &DeclSpec{BaseType: $2, IsStatic: true} }
	| EXTERN type_specifier
		{ $$ = &DeclSpec{BaseType: $2, IsExtern: true} }
	| STATIC CONST type_specifier
		{ $$ = &DeclSpec{BaseType: $3, IsStatic: true, IsConst: true} }
	| EXTERN CONST type_specifier
		{ $$ = &DeclSpec{BaseType: $3, IsExtern: true, IsConst: true} }
	/* ── inline function specifier combinations ── */
	| INLINE_KW type_specifier
		{ $$ = &DeclSpec{BaseType: $2, IsInline: true} }
	| STATIC INLINE_KW type_specifier
		{ $$ = &DeclSpec{BaseType: $3, IsStatic: true, IsInline: true} }
	| EXTERN INLINE_KW type_specifier
		{ $$ = &DeclSpec{BaseType: $3, IsExtern: true, IsInline: true} }
	| INLINE_KW STATIC type_specifier
		{ $$ = &DeclSpec{BaseType: $3, IsStatic: true, IsInline: true} }
	| INLINE_KW EXTERN type_specifier
		{ $$ = &DeclSpec{BaseType: $3, IsExtern: true, IsInline: true} }
	| STATIC INLINE_KW CONST type_specifier
		{ $$ = &DeclSpec{BaseType: $4, IsStatic: true, IsInline: true, IsConst: true} }
	| EXTERN INLINE_KW CONST type_specifier
		{ $$ = &DeclSpec{BaseType: $4, IsExtern: true, IsInline: true, IsConst: true} }
	| INLINE_KW CONST type_specifier
		{ $$ = &DeclSpec{BaseType: $3, IsInline: true, IsConst: true} }
	| INLINE_KW STATIC CONST type_specifier
		{ $$ = &DeclSpec{BaseType: $4, IsStatic: true, IsInline: true, IsConst: true} }
	/* trailing INLINE_KW: handles "extern type __inline" and similar */
	| declaration_specifiers INLINE_KW
		{ $$ = $1; $$.IsInline = true }
	/* ── const + type specifier ── */
	| CONST type_specifier
		{ $$ = &DeclSpec{BaseType: $2, IsConst: true} }
	/* ── Inline struct/union definition: [qualifiers] STRUCT Tag { fields } ── */
	| STRUCT ID '{' field_list '}'
		{ $$ = &DeclSpec{BaseType: structCType($2),
		    StructDef: &Node{Kind: KindStructDef, Name: $2, Children: $4}} }
	| STRUCT ATTR_PACKED ID '{' field_list '}'
		{ $$ = &DeclSpec{BaseType: structCType($3),
		    StructDef: &Node{Kind: KindStructDef, Name: $3, Children: $5, IsPacked: true}} }
	| STRUCT ID ATTR_PACKED '{' field_list '}'
		{ $$ = &DeclSpec{BaseType: structCType($2),
		    StructDef: &Node{Kind: KindStructDef, Name: $2, Children: $5, IsPacked: true}} }
	| STRUCT ID '{' field_list '}' ATTR_PACKED
		{ $$ = &DeclSpec{BaseType: structCType($2),
		    StructDef: &Node{Kind: KindStructDef, Name: $2, Children: $4, IsPacked: true}} }
	| STATIC STRUCT ID '{' field_list '}'
		{ $$ = &DeclSpec{BaseType: structCType($3), IsStatic: true,
		    StructDef: &Node{Kind: KindStructDef, Name: $3, Children: $5}} }
	| STATIC STRUCT ATTR_PACKED ID '{' field_list '}'
		{ $$ = &DeclSpec{BaseType: structCType($4), IsStatic: true,
		    StructDef: &Node{Kind: KindStructDef, Name: $4, Children: $6, IsPacked: true}} }
	| STATIC STRUCT ID '{' field_list '}' ATTR_PACKED
		{ $$ = &DeclSpec{BaseType: structCType($3), IsStatic: true,
		    StructDef: &Node{Kind: KindStructDef, Name: $3, Children: $5, IsPacked: true}} }
	| STATIC CONST STRUCT ID '{' field_list '}'
		{ $$ = &DeclSpec{BaseType: structCType($4), IsStatic: true, IsConst: true,
		    StructDef: &Node{Kind: KindStructDef, Name: $4, Children: $6}} }
	| STATIC CONST STRUCT ATTR_PACKED ID '{' field_list '}'
		{ $$ = &DeclSpec{BaseType: structCType($5), IsStatic: true, IsConst: true,
		    StructDef: &Node{Kind: KindStructDef, Name: $5, Children: $7, IsPacked: true}} }
	| STATIC CONST STRUCT ID '{' field_list '}' ATTR_PACKED
		{ $$ = &DeclSpec{BaseType: structCType($4), IsStatic: true, IsConst: true,
		    StructDef: &Node{Kind: KindStructDef, Name: $4, Children: $6, IsPacked: true}} }
	| EXTERN STRUCT ID '{' field_list '}'
		{ $$ = &DeclSpec{BaseType: structCType($3), IsExtern: true,
		    StructDef: &Node{Kind: KindStructDef, Name: $3, Children: $5}} }
	| EXTERN STRUCT ATTR_PACKED ID '{' field_list '}'
		{ $$ = &DeclSpec{BaseType: structCType($4), IsExtern: true,
		    StructDef: &Node{Kind: KindStructDef, Name: $4, Children: $6, IsPacked: true}} }
	| EXTERN STRUCT ID '{' field_list '}' ATTR_PACKED
		{ $$ = &DeclSpec{BaseType: structCType($3), IsExtern: true,
		    StructDef: &Node{Kind: KindStructDef, Name: $3, Children: $5, IsPacked: true}} }
	| EXTERN CONST STRUCT ID '{' field_list '}'
		{ $$ = &DeclSpec{BaseType: structCType($4), IsExtern: true, IsConst: true,
		    StructDef: &Node{Kind: KindStructDef, Name: $4, Children: $6}} }
	| EXTERN CONST STRUCT ATTR_PACKED ID '{' field_list '}'
		{ $$ = &DeclSpec{BaseType: structCType($5), IsExtern: true, IsConst: true,
		    StructDef: &Node{Kind: KindStructDef, Name: $5, Children: $7, IsPacked: true}} }
	| EXTERN CONST STRUCT ID '{' field_list '}' ATTR_PACKED
		{ $$ = &DeclSpec{BaseType: structCType($4), IsExtern: true, IsConst: true,
		    StructDef: &Node{Kind: KindStructDef, Name: $4, Children: $6, IsPacked: true}} }
	| CONST STRUCT ID '{' field_list '}'
		{ $$ = &DeclSpec{BaseType: structCType($3), IsConst: true,
		    StructDef: &Node{Kind: KindStructDef, Name: $3, Children: $5}} }
	| CONST STRUCT ATTR_PACKED ID '{' field_list '}'
		{ $$ = &DeclSpec{BaseType: structCType($4), IsConst: true,
		    StructDef: &Node{Kind: KindStructDef, Name: $4, Children: $6, IsPacked: true}} }
	| CONST STRUCT ID '{' field_list '}' ATTR_PACKED
		{ $$ = &DeclSpec{BaseType: structCType($3), IsConst: true,
		    StructDef: &Node{Kind: KindStructDef, Name: $3, Children: $5, IsPacked: true}} }
	/* ── Anonymous struct/union definition ── */
	| STRUCT '{' field_list '}'
		{ tag := yylex.(*lexer).nextAnon()
		  $$ = &DeclSpec{BaseType: structCType(tag),
		    StructDef: &Node{Kind: KindStructDef, Name: tag, Children: $3}} }
	| STRUCT ATTR_PACKED '{' field_list '}'
		{ tag := yylex.(*lexer).nextAnon()
		  $$ = &DeclSpec{BaseType: structCType(tag),
		    StructDef: &Node{Kind: KindStructDef, Name: tag, Children: $4, IsPacked: true}} }
	| STRUCT '{' field_list '}' ATTR_PACKED
		{ tag := yylex.(*lexer).nextAnon()
		  $$ = &DeclSpec{BaseType: structCType(tag),
		    StructDef: &Node{Kind: KindStructDef, Name: tag, Children: $3, IsPacked: true}} }
	| STATIC STRUCT '{' field_list '}'
		{ tag := yylex.(*lexer).nextAnon()
		  $$ = &DeclSpec{BaseType: structCType(tag), IsStatic: true,
		    StructDef: &Node{Kind: KindStructDef, Name: tag, Children: $4}} }
	| STATIC STRUCT ATTR_PACKED '{' field_list '}'
		{ tag := yylex.(*lexer).nextAnon()
		  $$ = &DeclSpec{BaseType: structCType(tag), IsStatic: true,
		    StructDef: &Node{Kind: KindStructDef, Name: tag, Children: $5, IsPacked: true}} }
	| STATIC STRUCT '{' field_list '}' ATTR_PACKED
		{ tag := yylex.(*lexer).nextAnon()
		  $$ = &DeclSpec{BaseType: structCType(tag), IsStatic: true,
		    StructDef: &Node{Kind: KindStructDef, Name: tag, Children: $4, IsPacked: true}} }
	| STATIC CONST STRUCT '{' field_list '}'
		{ tag := yylex.(*lexer).nextAnon()
		  $$ = &DeclSpec{BaseType: structCType(tag), IsStatic: true, IsConst: true,
		    StructDef: &Node{Kind: KindStructDef, Name: tag, Children: $5}} }
	| STATIC CONST STRUCT ATTR_PACKED '{' field_list '}'
		{ tag := yylex.(*lexer).nextAnon()
		  $$ = &DeclSpec{BaseType: structCType(tag), IsStatic: true, IsConst: true,
		    StructDef: &Node{Kind: KindStructDef, Name: tag, Children: $6, IsPacked: true}} }
	| STATIC CONST STRUCT '{' field_list '}' ATTR_PACKED
		{ tag := yylex.(*lexer).nextAnon()
		  $$ = &DeclSpec{BaseType: structCType(tag), IsStatic: true, IsConst: true,
		    StructDef: &Node{Kind: KindStructDef, Name: tag, Children: $5, IsPacked: true}} }
	| CONST STRUCT '{' field_list '}'
		{ tag := yylex.(*lexer).nextAnon()
		  $$ = &DeclSpec{BaseType: structCType(tag), IsConst: true,
		    StructDef: &Node{Kind: KindStructDef, Name: tag, Children: $4}} }
	| CONST STRUCT ATTR_PACKED '{' field_list '}'
		{ tag := yylex.(*lexer).nextAnon()
		  $$ = &DeclSpec{BaseType: structCType(tag), IsConst: true,
		    StructDef: &Node{Kind: KindStructDef, Name: tag, Children: $5, IsPacked: true}} }
	| CONST STRUCT '{' field_list '}' ATTR_PACKED
		{ tag := yylex.(*lexer).nextAnon()
		  $$ = &DeclSpec{BaseType: structCType(tag), IsConst: true,
		    StructDef: &Node{Kind: KindStructDef, Name: tag, Children: $4, IsPacked: true}} }
	| UNION '{' field_list '}'
		{ tag := yylex.(*lexer).nextAnon()
		  $$ = &DeclSpec{BaseType: structCType(tag), IsUnion: true,
		    StructDef: &Node{Kind: KindStructDef, Name: tag, Children: $3, IsUnion: true}} }
	| UNION ATTR_PACKED '{' field_list '}'
		{ tag := yylex.(*lexer).nextAnon()
		  $$ = &DeclSpec{BaseType: structCType(tag), IsUnion: true,
		    StructDef: &Node{Kind: KindStructDef, Name: tag, Children: $4, IsUnion: true, IsPacked: true}} }
	| UNION '{' field_list '}' ATTR_PACKED
		{ tag := yylex.(*lexer).nextAnon()
		  $$ = &DeclSpec{BaseType: structCType(tag), IsUnion: true,
		    StructDef: &Node{Kind: KindStructDef, Name: tag, Children: $3, IsUnion: true, IsPacked: true}} }
	| STATIC UNION '{' field_list '}'
		{ tag := yylex.(*lexer).nextAnon()
		  $$ = &DeclSpec{BaseType: structCType(tag), IsStatic: true, IsUnion: true,
		    StructDef: &Node{Kind: KindStructDef, Name: tag, Children: $4, IsUnion: true}} }
	| STATIC CONST UNION '{' field_list '}'
		{ tag := yylex.(*lexer).nextAnon()
		  $$ = &DeclSpec{BaseType: structCType(tag), IsStatic: true, IsConst: true, IsUnion: true,
		    StructDef: &Node{Kind: KindStructDef, Name: tag, Children: $5, IsUnion: true}} }
	| CONST UNION '{' field_list '}'
		{ tag := yylex.(*lexer).nextAnon()
		  $$ = &DeclSpec{BaseType: structCType(tag), IsConst: true, IsUnion: true,
		    StructDef: &Node{Kind: KindStructDef, Name: tag, Children: $4, IsUnion: true}} }
	;

gd_pointer
	: '*'
		{ $$ = ptrCType(nil) }
	| '*' CONST
		{ $$ = ptrCType(nil) }
	| '*' gd_pointer
		{ $$ = ptrCType($2) }
	| '*' CONST gd_pointer
		{ $$ = ptrCType($3) }
	;

gd_declarator
	: ID
		{ $$ = &Declarator{Name: $1} }
	| gd_pointer ID
		{ $$ = &Declarator{Name: $2, PtrChain: $1} }
	| gd_pointer CONST ID
		{ $$ = &Declarator{Name: $3, PtrChain: $1, IsConstPtr: true} }
	| ID '[' const_int_expr ']'
		{ $$ = &Declarator{Name: $1, IsArray: true, ArraySize: $3} }
	| ID '[' ']'
		{ $$ = &Declarator{Name: $1, IsArray: true, ArraySize: -1} }
	| ID '[' const_int_expr ']' '[' const_int_expr ']'
		{ $$ = &Declarator{Name: $1, IsArray: true, ArraySize: $3, Dim2: $6} }
	| ID '[' ']' '[' const_int_expr ']'
		{ $$ = &Declarator{Name: $1, IsArray: true, ArraySize: -1, Dim2: $5} }
	| gd_pointer ID '[' const_int_expr ']'
		{ $$ = &Declarator{Name: $2, PtrChain: $1, IsArray: true, ArraySize: $4} }
	| gd_pointer ID '[' ']'
		{ $$ = &Declarator{Name: $2, PtrChain: $1, IsArray: true, ArraySize: -1} }
	| gd_pointer CONST ID '[' const_int_expr ']'
		{ $$ = &Declarator{Name: $3, PtrChain: $1, IsConstPtr: true, IsArray: true, ArraySize: $5} }
	| gd_pointer CONST ID '[' ']'
		{ $$ = &Declarator{Name: $3, PtrChain: $1, IsConstPtr: true, IsArray: true, ArraySize: -1} }
	| '(' '*' ID ')' '(' fp_param_types ')'
		{ $$ = &Declarator{Name: $3, IsFuncPtr: true, FnParams: $6} }
	/* Double pointer to function: (**p)(void) */
	| '(' '*' '*' ID ')' '(' fp_param_types ')'
		{ $$ = &Declarator{Name: $4, IsFuncPtr: true, FnPtrPtr: true, FnParams: $7} }
	/* Pointer to a function returning a function pointer — one level deeper
	   than the sigset shape itself, e.g. a variable holding &sigset:
	   void (*(*fp)(int, void(*)(int)))(int). Both the inner function's own
	   params and the trailing returned-pointer signature are structural only
	   — gaston represents any such declarator as the same opaque TypeFuncPtr
	   (IsFuncPtr), matching the double-pointer-to-function case above. */
	| '(' '*' '(' '*' ID ')' '(' params ')' ')' '(' fp_param_types ')'
		{ $$ = &Declarator{Name: $5, IsFuncPtr: true, FnParams: $8, FnRetFn: true, FnRetParams: $12} }
	| '(' '*' ID '[' const_int_expr ']' ')' '(' fp_param_types ')'
		{ $$ = &Declarator{Name: $3, IsFuncPtr: true, FnParams: $9} }
	| '(' '*' '(' ID '[' const_int_expr ']' ')' ')' '(' fp_param_types ')'
		{ $$ = &Declarator{Name: $4, IsFuncPtr: true, FnParams: $11} }
	| ID '[' ID ']'
		{ $$ = &Declarator{Name: $1, IsArray: true, IsVLA: true, ArraySize: 0,
		    VLAExpr: &Node{Kind: KindVar, Name: $3}} }
	;

gd_init_declarator
	: gd_declarator
		{ $$ = $1 }
	| gd_declarator '=' expression
		{ $$ = $1; $$.Init = $3 }
	| gd_declarator '=' '{' init_list '}'
		{ $$ = $1; $$.Init = &Node{Kind: KindInitList, Children: $4} }
	| gd_declarator '=' '{' init_list ',' '}'
		{ $$ = $1; $$.Init = &Node{Kind: KindInitList, Children: $4} }
	| gd_declarator '=' '{' '}'
		{ $$ = $1; $$.Init = &Node{Kind: KindInitList} }
	;

gd_init_declarator_list
	: gd_init_declarator
		{ $$ = []*Declarator{$1} }
	| gd_init_declarator_list ',' gd_init_declarator
		{ $$ = append($1, $3) }
	;

gd_param_declarator
	: ID
		{ $$ = &Declarator{Name: $1} }
	| gd_pointer ID
		{ $$ = &Declarator{Name: $2, PtrChain: $1} }
	| gd_pointer
		{ $$ = &Declarator{PtrChain: $1} }
	| gd_pointer CONST ID
		{ $$ = &Declarator{Name: $3, PtrChain: $1, IsConstPtr: true} }
	| gd_pointer CONST
		{ $$ = &Declarator{PtrChain: $1, IsConstPtr: true} }
	| ID '[' const_int_expr ']'
		{ $$ = &Declarator{Name: $1, IsArray: true, ArraySize: $3} }
	| ID '[' ']'
		{ $$ = &Declarator{Name: $1, IsArray: true, ArraySize: -1} }
	| ID '[' const_int_expr ']' '[' const_int_expr ']'
		{ $$ = &Declarator{Name: $1, IsArray: true, ArraySize: $3, Dim2: $6} }
	| gd_pointer ID '[' const_int_expr ']'
		{ $$ = &Declarator{Name: $2, PtrChain: $1, IsArray: true, ArraySize: $4} }
	| gd_pointer ID '[' ']'
		{ $$ = &Declarator{Name: $2, PtrChain: $1, IsArray: true, ArraySize: -1} }
	| gd_pointer CONST ID '[' const_int_expr ']'
		{ $$ = &Declarator{Name: $3, PtrChain: $1, IsConstPtr: true, IsArray: true, ArraySize: $5} }
	| gd_pointer CONST ID '[' ']'
		{ $$ = &Declarator{Name: $3, PtrChain: $1, IsConstPtr: true, IsArray: true, ArraySize: -1} }
	| '(' '*' ID ')' '(' fp_param_types ')'
		{ $$ = &Declarator{Name: $3, IsFuncPtr: true, FnParams: $6} }
	| '(' '*' ')' '(' fp_param_types ')'
		{ $$ = &Declarator{IsFuncPtr: true, FnParams: $5} }
	;

gd_fun_declarator
	: ID '(' params ')'
		{ $$ = &FunDeclarator{Name: $1, Params: $3} }
	| ID '(' param_list ',' ELLIPSIS ')'
		{ $$ = &FunDeclarator{Name: $1,
		    Params: append($3, &Node{Kind: KindParam, Type: TypeVoid, Name: "..."})} }
	| gd_pointer ID '(' params ')'
		{ $$ = &FunDeclarator{Name: $2, PtrChain: $1, Params: $4} }
	| gd_pointer ID '(' param_list ',' ELLIPSIS ')'
		{ $$ = &FunDeclarator{Name: $2, PtrChain: $1,
		    Params: append($4, &Node{Kind: KindParam, Type: TypeVoid, Name: "..."})} }
	/* Parenthesized function name: type (name)(params) — prevents macro expansion (Lua API pattern) */
	| '(' ID ')' '(' params ')'
		{ $$ = &FunDeclarator{Name: $2, Params: $5, IsParenName: true} }
	| '(' ID ')' '(' param_list ',' ELLIPSIS ')'
		{ $$ = &FunDeclarator{Name: $2,
		    Params: append($5, &Node{Kind: KindParam, Type: TypeVoid, Name: "..."}), IsParenName: true} }
	| gd_pointer '(' ID ')' '(' params ')'
		{ $$ = &FunDeclarator{Name: $3, PtrChain: $1, Params: $6, IsParenName: true} }
	| gd_pointer '(' ID ')' '(' param_list ',' ELLIPSIS ')'
		{ $$ = &FunDeclarator{Name: $3, PtrChain: $1,
		    Params: append($6, &Node{Kind: KindParam, Type: TypeVoid, Name: "..."}), IsParenName: true} }
	| gd_pointer CONST ID '(' params ')'
		{ $$ = &FunDeclarator{Name: $3, PtrChain: $1, Params: $5} }
	| gd_pointer CONST ID '(' param_list ',' ELLIPSIS ')'
		{ $$ = &FunDeclarator{Name: $3, PtrChain: $1,
		    Params: append($5, &Node{Kind: KindParam, Type: TypeVoid, Name: "..."})} }
	/* Function returning a pointer to a function — the "sigset" shape from
	   musl's signal.h: T (*name(params))(params2). The trailing params2
	   describes the returned function pointer's own signature; gaston
	   treats every TypeFuncPtr opaquely (no stored callee signature, same
	   convention as GAST-18's function-pointer parameters), so params2 is
	   parsed via fp_param_types and discarded. No separate ELLIPSIS
	   alternative is needed: params already reduces through param_list,
	   which already covers a trailing ", ...". A duplicate ELLIPSIS-specific
	   production here creates an ambiguous second derivation for that same
	   input, which is why one was tried and reverted (see GAST-22). */
	| '(' '*' ID '(' params ')' ')' '(' fp_param_types ')'
		{ $$ = &FunDeclarator{Name: $3, Params: $5, ReturnsFuncPtr: true, RetFnParams: $9} }
	;

%%
