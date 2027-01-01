// grammar.y — C-minus grammar for the gaston compiler.
// Generate the parser with:  goyacc -o parser.go grammar.y
//
// Dangling-else resolved via %prec LOWER_THAN_ELSE.
%{
package main

%}

%union {
	pos    srcPos // of a token; of a nonterminal, that of its first token
	ival   int
	fval   quad
	kind   TypeKind // type of a NUM or FNUM literal
	sval   string
	node   *Node
	nodes  []*Node
	spec   specifier
	sspec  *structSpec
	attrs  declAttrs
	ehead  enumHead
	dspec  *DeclSpec
	deriv  derivation
	derivs []derivation
	declr  *Declarator
	declrs []*Declarator
	group  *declGroup
	label  *asmLabel
	flag   bool
	fhead  *funcHead
	tname  *TypeName
}

// Literals
%token <ival> NUM CHAR_LIT
%token <fval> FNUM
%token <sval> ID STRING_LIT

// Keywords
%token <ival> CONST
%token INT VOID IF ELSE WHILE RETURN FOR DO BREAK CONTINUE CHAR EXTERN GOTO
%token BOOL NULLPTR ENUM_COLON
/* A ";" in a parameter list. */
%token FORWARD_SEMI
%token LONG UNSIGNED SHORT FLOAT DOUBLE STRUCT SIZEOF ENUM UNION TYPEDEF STATIC VA_ARG TYPEOF INT128 SIGNED
%token SWITCH CASE DEFAULT AUTO_TYPE TYPES_COMPATIBLE OFFSETOF CONVERTVECTOR
%token <ival> ATTR_PACKED ATTR_ALIGNED ATTR_MODE ATTR_OTHER
%token <ival> STD_ATTR
%token ATTR_TRANSPARENT
%token <ival> ATTR_TYPE
%token HAS_ATTRIBUTE
%token ALIGNAS
%token CONST_ARG
%token ATOMIC_SPEC
%token ALIGNOF GENERIC
%token COMPLEX
%token <sval> PARTOP
%token <fval> IMAGNUM
%token STATIC_ASSERT
%token ASM_KW
%token INLINE_KW REGISTER AUTO CONSTEXPR
%token <sval> THREAD
%token NORETURN EXTENSION
%token <sval> TYPENAME

// Multi-character operators
%token LE GE EQ NE LSHIFT RSHIFT
%token INC DEC PLUSEQ MINUSEQ STAREQ DIVEQ MODEQ
%token ANDEQ OREQ XOREQ SHLEQ SHREQ
%token ARROW ELLIPSIS
%token LOCAL_LABEL
%token ANDAND OROR
%token QUESTION

// Types for non-terminals
%type <node>  program
%type <nodes> declaration nested_function external_declaration declaration_list for_declaration
%type <nodes> member member_list parameters last_parameters parameter_list identifier_list
%type <nodes> asm_labels asm_operands asm_operand_list asm_clobbers asm_clobber_list enum_list args arg_list init_list designator_list block_item_list generic_assoc_list
%type <ival>  const_int_expr type_keyword struct_or_union qualifiers_opt array_qualifiers array_qualifier
%type <node>  asm_label_name asm_stmt asm_operand enumerator parameter compound_stmt postfix_expr generic_assoc offsetof_member attributed
%type <node>  init_entry assign_expr initializer designator
%type <node>  statement substatement expression_stmt selection_stmt iteration_stmt for_stmt do_while_stmt switch_stmt unlabeled_statement other_statement label return_stmt break_stmt continue_stmt goto_stmt
%type <node>  opt_expression
%type <node>  expression comma_expr primary_expr unary_expr cast_expr term additive_expression shift_expression
%type <node>  relational_expression equality_expression bitand_expression bitxor_expression bitor_expression
%type <node>  logical_and_expression logical_or_expression ternary_expression
%type <tname> type_name storage_type_name
%type <sval>  assignop member_name asm_template
%type <ehead> enum_head fixed_enum
%type <spec>   specifier base_specifier
%type <sspec>  struct_specifier enum_specifier
%type <attrs>  type_attribute type_attributes tag_attributes
%type <dspec>  enum_base enum_base_specifiers specifier_list declaration_specifiers type_specifiers old_declarator_list
%type <deriv>  array_suffix
%type <derivs> pointer
%type <declr>  declarator direct_declarator named_declarator untyped_declarator member_declarator abstract_declarator direct_abstract_declarator
%type <declrs> member_declarator_list
%type <label>  asm_label
%type <flag>   asm_qualifiers
%type <group>  init_declarator_list untyped_declarator_list
%type <fhead>  function_head typed_head

// Resolve dangling-else: ELSE binds to the nearest IF.
%nonassoc LOWER_THAN_ELSE
%nonassoc ELSE

// An attribute after a struct specifier belongs to that, not to the declaration.
%nonassoc BELOW_ATTR
%nonassoc ATTR_PACKED ATTR_ALIGNED ATTR_MODE ATTR_TRANSPARENT ATTR_TYPE ATTR_OTHER

%%

program
	: declaration_list
		{ l := yylex.(*lexer)
		  decls := append($1, l.endOfUnit($1)...)
		  l.result = l.finishProgram(append(decls, l.endOfFile()...)) }
	| CONST_ARG '(' const_int_expr ')'  /* an attribute argument: see constArg */
		{ yylex.(*lexer).constVal = $3 }
	;

declaration_list
	: declaration_list external_declaration
		{ $$ = append($1, $2...) }
	| /* empty */
		{ $$ = nil }
	;

external_declaration
	: declaration              { $$ = yylex.(*lexer).withPending($1) }
	| function_head old_end compound_stmt
		{ $$ = yylex.(*lexer).withPending(yylex.(*lexer).defined(yylex.(*lexer).endFunction($1, $3))) }
	| EXTENSION function_head old_end compound_stmt
		{ $$ = yylex.(*lexer).withPending(yylex.(*lexer).extended(yylex.(*lexer).defined(yylex.(*lexer).endFunction($2, $4)))) }
	| function_head old_declarations old_end compound_stmt
		{ $$ = yylex.(*lexer).withPending(yylex.(*lexer).defined(yylex.(*lexer).endFunction($1, $4))) }
	| untyped_declarator_list ';'
		{ $$ = yylex.(*lexer).withPending(yylex.(*lexer).applyAttrs($1.nodes)) }
	| asm_template ')' ';'     { yylex.(*lexer).fileAsm($1); $$ = nil }
	| ';'                      { yylex.(*lexer).gnuC($<pos>1, fileSemicolon); $$ = nil }
	| EXTENSION ';'            { $$ = yylex.(*lexer).extended(nil) }
	;

function_head
	: typed_head               { $$ = $1 }
	| declarator type_attributes %prec BELOW_ATTR
		{ $1.attrs.add($2); $$ = yylex.(*lexer).oldFunctionHead(yylex.(*lexer).noSpecifiers($1, true), $1) }
	;

typed_head
	: declaration_specifiers declarator type_attributes %prec BELOW_ATTR
		{ $2.attrs.add($3); $$ = yylex.(*lexer).oldFunctionHead($1, $2) }
	;

/* A function in the body of another (GNU): nested.go. */
nested_function
	: typed_head old_end compound_stmt
		{ $$ = yylex.(*lexer).defined(yylex.(*lexer).endFunction($1, $3)) }
	| typed_head old_declarations old_end compound_stmt
		{ $$ = yylex.(*lexer).defined(yylex.(*lexer).endFunction($1, $4)) }
	| EXTENSION nested_function
		{ $$ = yylex.(*lexer).extended($2) }
	;

/* Without declaration specifiers, which only file scope allows: an int. */
untyped_declarator_list
	: untyped_declarator
		{ $$ = yylex.(*lexer).declare(&declGroup{spec: yylex.(*lexer).noSpecifiers($1, false)}, $1) }
	| untyped_declarator_list ',' type_attributes untyped_declarator
		{ $4.attrs.add($3); $$ = yylex.(*lexer).declare($1, $4) }
	;

untyped_declarator
	: named_declarator                                { $$ = $1 }
	| named_declarator '=' statement_part initializer { $$ = $1; yylex.(*lexer).endInit($1, $4) }
	;

/* ── Old-style definitions (C11 6.9.1p6): see oldc.go ── */
old_declarations
	: old_begin old_declaration
	| old_declarations old_begin old_declaration
	;

/* Reduced right after the semicolon, before the lexer reads on. */
old_declaration
	: old_declarator_list ';'        { yylex.(*lexer).endOldDecl() }
	| type_specifiers ';'            { yylex.(*lexer).oldEmptyDecl(); yylex.(*lexer).endOldDecl() }
	;

/* Reduced when a declaration of parameters follows. */
old_begin
	: /* empty */                    { yylex.(*lexer).beginOldDecl() }
	;

/* Reduced when the body follows. */
old_end
	: /* empty */                    { yylex.(*lexer).endOldParams() }
	;

old_declarator_list
	: type_specifiers declarator type_attributes
		{ $2.attrs.add($3); $$ = $1; yylex.(*lexer).oldParam($1, $2) }
	| old_declarator_list ',' type_attributes declarator type_attributes
		{ $4.attrs.add($3); $4.attrs.add($5); $$ = $1; yylex.(*lexer).oldParam($1, $4) }
	;

/* ── Declarations (C11 6.7) ─────────────────────────────────────────────────
   One declaration rule serves file scope, blocks and "for"; one declarator rule
   serves variables, members, parameters, typedefs and prototypes. decl.go turns
   specifiers and declarators into types.

   The lexer tells typedef names (TYPENAME) from other identifiers (ID) by scope,
   and returns ID for a typedef name that is being redeclared. */

declaration
	: init_declarator_list ';'       { $$ = yylex.(*lexer).applyAttrs($1.nodes) }
	| declaration_specifiers ';'     { yylex.(*lexer).emptyDecl($1); $$ = nil }
	| fixed_enum ';'                 { yylex.(*lexer).fixedEnumDecl($1); $$ = nil }
	| static_assert                  { $$ = nil }
	| EXTENSION declaration          { $$ = yylex.(*lexer).extended($2) }
	| STD_ATTR ';'                   { yylex.(*lexer).stdAlone($1); $$ = nil }
	;

static_assert
	: STATIC_ASSERT '(' const_int_expr ',' STRING_LIT ')' ';'
		{ yylex.(*lexer).staticAssert($3, $5) }
	| STATIC_ASSERT '(' const_int_expr ')' ';'
		{ yylex.(*lexer).gnuC($<pos>1, assertString); yylex.(*lexer).staticAssert($3, "") }
	;

/* The specifiers are part of the list so that every declarator can be processed
   before the next one, which may refer to it, is parsed. */
init_declarator_list
	: declaration_specifiers named_declarator
		{ $$ = yylex.(*lexer).declare(&declGroup{spec: $1}, $2) }
	| declaration_specifiers named_declarator '='
		{ yylex.(*lexer).beginInit($1, $2) }
	  initializer
		{ yylex.(*lexer).endInit($2, $5); $$ = yylex.(*lexer).declare(&declGroup{spec: $1}, $2) }
	| init_declarator_list ',' type_attributes named_declarator
		{ $4.attrs.add($3); $$ = yylex.(*lexer).declare($1, $4) }
	| init_declarator_list ',' type_attributes named_declarator '='
		{ $4.attrs.add($3); yylex.(*lexer).beginInit($1.spec, $4) }
	  initializer
		{ yylex.(*lexer).endInit($4, $7); $$ = yylex.(*lexer).declare($1, $4) }
	;

named_declarator
	: declarator type_attributes                            { $$ = $1; $$.attrs.add($2) }
	| declarator asm_label type_attributes                  { $$ = $1; $$.label = $2; $$.attrs.add($3) }
	;

asm_label
	: ASM_KW '(' STRING_LIT ')'
		{ $$ = &asmLabel{$3} }
	;

/* "[[a]]" (STD_ATTR, see stdattr.go) in front of the specifiers is for what is
   declared, at their end for the type. */
declaration_specifiers
	: type_specifiers            { $$ = $1 }
	| STD_ATTR specifier_list
		{ $$ = yylex.(*lexer).endSpecifiers(yylex.(*lexer).stdDecl($1, $2)) }
	| STD_ATTR specifier_list STD_ATTR
		{ $$ = yylex.(*lexer).stdType(yylex.(*lexer).endSpecifiers(yylex.(*lexer).stdDecl($1, $2)), $3) }
	;

/* The specifiers of a type name, which has nothing an attribute in front
   could be for, and of the parameters of an old-style definition. */
type_specifiers
	: specifier_list             { $$ = yylex.(*lexer).endSpecifiers($1) }
	| specifier_list STD_ATTR
		{ $$ = yylex.(*lexer).stdType(yylex.(*lexer).endSpecifiers($1), $2) }
	;

/* Any order: which combinations are valid is decided by endSpecifiers. */
specifier_list
	: specifier                  { $$ = new(DeclSpec).with($1) }
	| specifier_list specifier   { $$ = $1.with($2) }
	;

specifier
	: TYPEDEF             { $$ = storageSpecifier(TYPEDEF) }
	| STATIC              { $$ = storageSpecifier(STATIC) }
	| EXTERN              { $$ = storageSpecifier(EXTERN) }
	| REGISTER            { $$ = storageSpecifier(REGISTER) }
	| AUTO                { $$ = storageSpecifier(AUTO) }
	| CONSTEXPR           { $$ = constexprSpecifier }
	| THREAD              { $$ = threadInParens($1) }
	| INLINE_KW           { $$ = func(ds *DeclSpec) { ds.IsInline = true } }
	| NORETURN            { $$ = func(ds *DeclSpec) { ds.noreturn = true } }
	| ALIGNAS '(' const_int_expr ')'
		{ $$ = yylex.(*lexer).alignSpecifier($3) }
	| ALIGNAS '(' type_name ')'
		{ $$ = yylex.(*lexer).alignSpecifier(yylex.(*lexer).alignOf($3, "_Alignas")) }
	| base_specifier      { $$ = $1 }
	| AUTO_TYPE           { $$ = autoSpecifier }
	| struct_specifier    { $$ = yylex.(*lexer).tagSpecifier($1) }
	| enum_specifier      { $$ = yylex.(*lexer).tagSpecifier($1) }
	;

/* Those that the underlying type of an enum may have. */
base_specifier
	: CONST               { $$ = yylex.(*lexer).qualifier($<pos>1, $<sval>1, qualifiers($1)) }
	| type_attribute      { $$ = attrSpecifier($1) }
	| type_keyword        { $$ = keywordSpecifier($1) }
	| TYPENAME            { $$ = typeSpecifier(yylex.(*lexer).lookupTypedefCType($1)) }
	| TYPEOF '(' comma_expr ')'
		{ $$ = yylex.(*lexer).typeofExpression($<ival>1, $3, $<flag>1) }
	| TYPEOF '(' type_name ')'
		{ $$ = typeofName($3, $<flag>1) }
	| ATOMIC_SPEC '(' type_name ')'
		{ $$ = typeSpecifier(yylex.(*lexer).atomicType(yylex.(*lexer).fixedType($3).CT)) }
	;

type_keyword
	: VOID      { $$ = VOID }
	| CHAR      { $$ = CHAR }
	| SHORT     { $$ = SHORT }
	| INT       { $$ = INT }
	| LONG      { $$ = LONG }
	| FLOAT     { $$ = FLOAT }
	| DOUBLE    { $$ = DOUBLE }
	| SIGNED    { $$ = SIGNED }
	| UNSIGNED  { $$ = UNSIGNED }
	| INT128    { $$ = INT128 }
	| COMPLEX   { $$ = COMPLEX }
	| BOOL      { $$ = BOOL }
	;

/* The lexer collects all other attributes, and "aligned" away from a struct or
   union body: see attrs.go. ATTR_OTHER only says that some stand there. */
type_attribute
	: ATTR_PACKED         { $$ = declAttrs{packed: true, ofEnum: $1 != 0} }
	| ATTR_ALIGNED        { $$ = declAttrs{align: $1} }
	| ATTR_MODE           { $$ = modeAttr($1) }
	| ATTR_TRANSPARENT    { $$ = declAttrs{transparent: true} }
	| ATTR_TYPE           { $$ = yylex.(*lexer).typeAttrSaid($1) }
	| ATTR_OTHER          { $$ = declAttrs{} }
	;

type_attributes
	: type_attributes type_attribute  { $$ = $1; $$.addType($2) }
	| /* empty */                     { $$ = declAttrs{} }
	;

struct_or_union
	: STRUCT              { $$ = 0 }
	| UNION               { $$ = 1 }
	;

/* An attribute right after the tag or the closing brace belongs to the type. */
struct_specifier
	: struct_or_union tag_attributes ID type_attributes %prec BELOW_ATTR
		{ $$ = yylex.(*lexer).stdTagOnly(yylex.(*lexer).declaredTag(&structSpec{typ: structCType($3), attrs: $4}), $2) }
	| struct_or_union tag_attributes ID '{' member_list '}' type_attributes %prec BELOW_ATTR
		{ $2.addType($7); $$ = yylex.(*lexer).defineStruct($1 == 1, $3, yylex.(*lexer).stdTagDefined($3, $2), $5) }
	| struct_or_union tag_attributes '{' member_list '}' type_attributes %prec BELOW_ATTR
		{ $2.addType($6); $$ = yylex.(*lexer).defineStruct($1 == 1, "", $2, $4) }
	;

/* "struct [[a]] s": the type's, like the attributes that follow. */
tag_attributes
	: type_attributes           { $$ = $1 }
	| STD_ATTR type_attributes  { $$ = yylex.(*lexer).stdTag($1); $$.addType($2) }
	;

member_list
	: member_list member  { $$ = append($1, $2...) }
	| /* empty */         { $$ = nil }
	;

member
	: declaration_specifiers member_declarator_list ';'
		{ $$ = yylex.(*lexer).applyAttrs(yylex.(*lexer).members($1, $2)) }
	| fixed_enum ';'      { yylex.(*lexer).emptyMember(); $$ = nil }
	| declaration_specifiers ';'
		{ $$ = yylex.(*lexer).applyAttrs(yylex.(*lexer).members($1, nil)) }
	| static_assert       { $$ = nil }
	| EXTENSION member    { $$ = yylex.(*lexer).extended($2) }
	| ';'                 { $$ = nil }
	;

member_declarator_list
	: member_declarator                             { $$ = []*Declarator{$1} }
	| member_declarator_list ',' member_declarator  { $$ = append($1, $3) }
	;

/* The width is a constant expression: musl's alltypes.h has
   "int :8*(sizeof(T)-sizeof(long))*(A==B);". */
member_declarator
	: declarator type_attributes                     { $$ = $1; $$.attrs.add($2) }
	| declarator ':' const_int_expr type_attributes  { w := $3; $$ = $1; yylex.(*lexer).looseConst("bit-field '" + $1.Name + "' width not an integer constant expression"); $$.width = &w; $$.attrs.add($4) }
	| ':' const_int_expr type_attributes        { w := $2; yylex.(*lexer).looseConst("bit-field '<anonymous>' width not an integer constant expression"); $$ = &Declarator{width: &w, attrs: $3} }
	;

/* "packed" between "enum" and the tag or the brace belongs to the type that is
   defined; gcc says nothing of it before a tag that is only referred to. */
enum_specifier
	: ENUM type_attributes ID      { $$ = yylex.(*lexer).enumRef($3) }
	| ENUM STD_ATTR type_attributes ID
		{ $$ = yylex.(*lexer).stdTagOnly(yylex.(*lexer).enumRef($4), yylex.(*lexer).stdEnum($2, false)) }
	| enum_head enum_list '}'      { $$ = yylex.(*lexer).enumSpec($1.spec, $2); $$.attrs.add($1.attrs) }
	| enum_head enum_list ',' '}'  { yylex.(*lexer).gnuC($<pos>3, enumComma); $$ = yylex.(*lexer).enumSpec($1.spec, $2); $$.attrs.add($1.attrs) }
	;

/* "enum [[a]] e {": the type's, like the attributes that follow. */
enum_head
	: ENUM type_attributes '{'
		{ $$ = yylex.(*lexer).openHead(enumHead{spec: &structSpec{typ: &CType{}, attrs: $2}}) }
	| ENUM type_attributes ID '{'
		{ $$ = yylex.(*lexer).openHead(enumHead{spec: &structSpec{typ: &CType{Enum: $3}, attrs: $2}}) }
	| ENUM STD_ATTR type_attributes '{'
		{ $$ = yylex.(*lexer).openHead(stdEnumHead("", $3, yylex.(*lexer).stdEnum($2, true))) }
	| ENUM STD_ATTR type_attributes ID '{'
		{ $$ = yylex.(*lexer).openHead(stdEnumHead($4, $3, yylex.(*lexer).stdTagDefined($4, yylex.(*lexer).stdEnum($2, true)))) }
	| fixed_enum '{'
		{ $$ = yylex.(*lexer).openHead(yylex.(*lexer).fixedEnumBody($1)) }
	;

fixed_enum
	: ENUM type_attributes ENUM_COLON enum_base
		{ $$ = yylex.(*lexer).fixedEnum($<pos>1, noStdAttrs, $2, "", $4) }
	| ENUM type_attributes ID ENUM_COLON enum_base
		{ $$ = yylex.(*lexer).fixedEnum($<pos>1, noStdAttrs, $2, $3, $5) }
	| ENUM STD_ATTR type_attributes ENUM_COLON enum_base
		{ $$ = yylex.(*lexer).fixedEnum($<pos>1, $2, $3, "", $5) }
	| ENUM STD_ATTR type_attributes ID ENUM_COLON enum_base
		{ $$ = yylex.(*lexer).fixedEnum($<pos>1, $2, $3, $4, $6) }
	;

enum_base
	: enum_base_specifiers           { $$ = $1 }
	| enum_base_specifiers STD_ATTR  { yylex.(*lexer).stdIgnored($2); $$ = $1 }
	;

enum_base_specifiers
	: base_specifier                       { $$ = new(DeclSpec).with($1) }
	| enum_base_specifiers base_specifier  { $$ = $1.with($2) }
	;

declarator
	: direct_declarator            { $$ = $1 }
	| pointer direct_declarator    { $$ = $2.derive($1...) }
	;

direct_declarator
	: ID                                     { $$ = yylex.(*lexer).declarator($<pos>1, $1) }
	| '(' declarator ')'                     { $$ = yylex.(*lexer).inParens($2, $<ival>1) }
	| direct_declarator array_suffix         { $$ = $1.derive($2) }
	| direct_declarator '(' prototype parameters ')'
		{ $$ = $1.derive(yylex.(*lexer).funcDeriv($4)); yylex.(*lexer).endProto(true) }
	| direct_declarator '(' identifier_list ')'  { $$ = $1.derive(derivation{kind: TypeFuncPtr, names: $3}) }
	/* "[[a]]" after the name is for what is declared, after an array or a
	   function declarator for that type: stdattr.go. It is a rule of its
	   own, so that the declarator in front of it is reduced as soon as
	   without it: the lexer follows the parser (endProto). */
	| direct_declarator STD_ATTR             { $$ = yylex.(*lexer).stdDeclarator($1, $2) }
	;

identifier_list
	: ID                            { $$ = []*Node{oldName($<pos>1, $1)} }
	| identifier_list ',' ID        { $$ = append($1, oldName($<pos>3, $3)) }
	;

/* From the declared name outwards: the last star comes first. */
pointer
	: '*' qualifiers_opt                { $$ = []derivation{yylex.(*lexer).pointer($<ival>1, $2, true)} }
	| '*' qualifiers_opt pointer        { $$ = append($3, yylex.(*lexer).pointer($<ival>1, $2, false)) }
	/* "* [[a]]": the pointer type's */
	| '*' STD_ATTR qualifiers_opt
		{ $$ = []derivation{yylex.(*lexer).stdPointer(yylex.(*lexer).pointer($<ival>1, $3, true), $2)} }
	| '*' STD_ATTR qualifiers_opt pointer
		{ $$ = append($4, yylex.(*lexer).stdPointer(yylex.(*lexer).pointer($<ival>1, $3, false), $2)) }
	;

qualifiers_opt
	: qualifiers_opt CONST
		{ $$ = int(yylex.(*lexer).addQualifier($<pos>2, $<sval>2, qualifiers($1), qualifiers($2))) }
	| /* empty */                  { $$ = 0 }
	;

array_suffix
	: '[' ']'                                { $$ = derivation{kind: TypeIntArray} }
	| '[' '*' ']'                            { yylex.(*lexer).gnuC($<pos>1, starC90); $$ = derivation{kind: TypeIntArray, star: true} }
	| '[' array_qualifiers ']'               { $$ = yylex.(*lexer).qualifiedArray($<pos>1, $2, nil) }
	| '[' array_qualifiers '*' ']'           { $$ = yylex.(*lexer).qualifiedStar($<pos>1, $2) }
	| '[' expression ']'                     { $$ = derivation{kind: TypeIntArray, bound: $2} }
	| '[' array_qualifiers expression ']'    { $$ = yylex.(*lexer).qualifiedArray($<pos>1, $2, $3) }
	;

array_qualifiers
	: array_qualifiers array_qualifier       { $$ = yylex.(*lexer).arrayQualifiers($<pos>2, $<sval>2, $1, $2) }
	| array_qualifier                        { $$ = $1 }
	;

array_qualifier
	: STATIC                                 { $$ = arrayStatic }
	| CONST                                  { $$ = $1 }
	;

/* A parameter list is a scope: see prototype.go. */
prototype
	: /* empty */                   { yylex.(*lexer).beginProto() }
	;

/* GNU: "(int n; int a[n], int n)" declares n in front of its place. */
parameters
	: last_parameters                       { $$ = $1 }
	| forward_parameters last_parameters    { $$ = yylex.(*lexer).endForward($2) }
	;

forward_parameters
	: parameter_list FORWARD_SEMI                      { yylex.(*lexer).forward($1) }
	| forward_parameters parameter_list FORWARD_SEMI   { yylex.(*lexer).forward($2) }
	;

last_parameters
	: parameter_list                { $$ = $1 }
	| parameter_list ',' ELLIPSIS   { $$ = append($1, &Node{Pos: $<pos>3, Kind: KindParam, Type: TypeVoid, Name: "..."}) }
	| ELLIPSIS                      { yylex.(*lexer).gnuC($<pos>1, onlyEllipsis); $$ = []*Node{{Pos: $<pos>1, Kind: KindParam, Type: TypeVoid, Name: "..."}} }
	| /* empty */                   { $$ = nil }
	;

parameter_list
	: parameter                     { $$ = []*Node{$1} }
	| parameter_list ',' parameter  { $$ = append($1, $3) }
	;

parameter
	: declaration_specifiers declarator type_attributes
		{ $2.attrs.add($3); $$ = yylex.(*lexer).param($1, $2) }
	| declaration_specifiers abstract_declarator type_attributes
		{ $2.attrs.add($3); $$ = yylex.(*lexer).param($1, $2) }
	| declaration_specifiers
		{ $$ = yylex.(*lexer).param($1, &Declarator{}) }
	;

type_name
	: storage_type_name                    { $$ = yylex.(*lexer).plainType($1, "a type name") }
	;

/* That of a compound literal may have a storage class. Until the brace it can
   be that of a cast, or the operand of sizeof. */
storage_type_name
	: type_specifiers                      { $$ = yylex.(*lexer).typeName($1, &Declarator{}) }
	| type_specifiers abstract_declarator  { $$ = yylex.(*lexer).typeName($1, $2) }
	;

abstract_declarator
	: pointer                               { $$ = (&Declarator{}).derive($1...) }
	| direct_abstract_declarator            { $$ = $1 }
	| pointer direct_abstract_declarator    { $$ = $2.derive($1...) }
	;

direct_abstract_declarator
	: '(' abstract_declarator ')'                    { $$ = yylex.(*lexer).inParens($2, $<ival>1) }
	| array_suffix                                   { $$ = (&Declarator{}).derive($1) }
	| '(' prototype parameters ')'
		{ $$ = (&Declarator{}).derive(yylex.(*lexer).funcDeriv($3)); yylex.(*lexer).endProto(false) }
	| direct_abstract_declarator array_suffix        { $$ = $1.derive($2) }
	| direct_abstract_declarator '(' prototype parameters ')'
		{ $$ = $1.derive(yylex.(*lexer).funcDeriv($4)); yylex.(*lexer).endProto(false) }
	| direct_abstract_declarator STD_ATTR            { $$ = yylex.(*lexer).stdDeclarator($1, $2) }
	;

/* C99-style block: declarations and statements may be freely mixed. */
block_item_list
	: block_item_list unlabeled_statement
		{ yylex.(*lexer).blockItem(itemStatement, $<pos>2); $$ = append($1, yylex.(*lexer).withPending([]*Node{$2})...) }
	/* A label may precede a declaration or the closing brace (C23). */
	| block_item_list label
		{ $2.Children = append($2.Children, &Node{Pos: $<pos>2, Kind: KindExprStmt})
		  yylex.(*lexer).blockItem(itemLabel, $<pos>2)
		  $$ = append($1, yylex.(*lexer).withPending([]*Node{$2})...) }
	| block_item_list declaration
		{ yylex.(*lexer).afterLabel($1, labelOnDeclaration); yylex.(*lexer).blockItem(itemDeclaration, $<pos>2)
		  $$ = append($1, yylex.(*lexer).withPending($2)...) }
	| block_item_list nested_function
		{ yylex.(*lexer).afterLabel($1, labelOnDeclaration); yylex.(*lexer).blockItem(itemDeclaration, $<pos>2)
		  $$ = append($1, yylex.(*lexer).withPending($2)...) }
	| local_labels
		{ yylex.(*lexer).localLabelsEnd(); yylex.(*lexer).blockItem(blockBegins, srcPos{}); $$ = nil }
	;

/* "__label__ a, b;" (GNU) declares labels of the block, before anything else
   in it. */
local_labels
	: /* empty */
		{ yylex.(*lexer).beginBlock() }
	| local_labels LOCAL_LABEL local_label_names ';'
		{ yylex.(*lexer).localLabelsAt = yylex.(*lexer).srcPos }
	;

local_label_names
	: ID                        { yylex.(*lexer).localLabel($1) }
	| local_label_names ',' ID  { yylex.(*lexer).localLabel($3) }
	;

generic_assoc
	: type_name ':' assign_expr
		{ $$ = yylex.(*lexer).assocType($1).node(KindGenericAssoc); $$.Children = []*Node{$3}; $$.Pos = $<pos>1 }
	| DEFAULT ':' assign_expr
		{ $$ = &Node{Pos: $<pos>1, Kind: KindGenericAssoc, Name: "default", Children: []*Node{$3}} }
	;

init_list
	: init_entry
		{ $$ = []*Node{$1} }
	| init_list ',' init_entry
		{ $$ = append($1, $3) }
	;

init_entry
	: initializer
		{ $$ = &Node{Pos: $<pos>1, Kind: KindInitEntry, Op: "", Children: []*Node{$1}} }
	/* C99 designation: any mix of ".member" and "[index]", e.g. ".u.s[1] = x" */
	| designator_list '=' initializer
		{ yylex.(*lexer).gnuC($1[0].Pos, designatorC90); $$ = designatedEntry($1, $3) }
	/* The forms that GNU C had before C99: "[index] x" and "member: x" (oldc.go) */
	| designator_list initializer
		{ $$ = designatedEntry(yylex.(*lexer).oldIndex($1), $2) }
	| member_name ':' initializer
		{ $$ = designatedEntry(yylex.(*lexer).oldMember($<pos>1, $1), $3) }
	;

designator_list
	: designator                  { $$ = []*Node{$1} }
	| designator_list designator  { $$ = append($1, $2) }
	;

designator
	: '.' member_name             { $$ = &Node{Pos: $<pos>1, Kind: KindInitEntry, Op: ".", Name: $2} }
	| '[' const_int_expr ']'      { yylex.(*lexer).looseConst(looseIndex); $$ = &Node{Pos: $<pos>1, Kind: KindInitEntry, Op: "[", Val: $2} }
	/* GNU: a range of elements that all get the value */
	| '[' const_int_expr ELLIPSIS const_int_expr ']'
		{ yylex.(*lexer).looseConst(looseIndex); yylex.(*lexer).gnuC($<pos>1, rangeDesignator); $$ = yylex.(*lexer).rangeDesignator($<pos>1, $2, $4) }
	;

initializer
	: assign_expr                 { $$ = $1 }
	| '{' init_list '}'           { $$ = &Node{Pos: $<pos>1, Kind: KindInitList, Children: $2} }
	| '{' init_list ',' '}'       { $$ = &Node{Pos: $<pos>1, Kind: KindInitList, Children: $2} }
	| '{' '}'                     { yylex.(*lexer).gnuC($<pos>1, emptyBraces); $$ = &Node{Pos: $<pos>1, Kind: KindInitList} }
	;

assign_expr
	: expression
		{ $$ = $1 }
	;

compound_stmt
	: '{' block_item_list '}'
		{ yylex.(*lexer).closed = $<pos>3; yylex.(*lexer).afterLabel($2, labelAtEnd); notes := yylex.(*lexer).endBlock($2); $$ = &Node{Pos: $<pos>1, Kind: KindCompound, Children: $2, Notes: notes} }
	;

statement
	: unlabeled_statement { $$ = $1 }
	| label statement_part statement
		{ $$ = $1; $$.Children = append($$.Children, yylex.(*lexer).partStatement($3)) }
	;

/* Reduced where a part begins whose array sizes are computed there and not in
   front of the statement: see beginPart. */
statement_part
	: /* empty */         { yylex.(*lexer).beginPart() }
	;

/* case/default are ordinary labels: they may appear at any nesting depth
   inside the switch body (C11 §6.8.1). */
label
	: ID ':'              { $$ = &Node{Pos: $<pos>1, Kind: KindLabel, Name: $1} }
	| CASE ternary_expression ':'
		{ $$ = &Node{Pos: $<pos>1, Kind: KindCase, Children: []*Node{$2}} }
	| CASE ternary_expression ELLIPSIS ternary_expression ':'
		{ yylex.(*lexer).gnuC($<pos>1, rangeCase); $$ = &Node{Pos: $<pos>1, Kind: KindCase, Val: caseRange, Children: []*Node{$2, $4}} }
	| DEFAULT ':'         { $$ = &Node{Pos: $<pos>1, Kind: KindCase, Val: -1} }
	| STD_ATTR label      { yylex.(*lexer).stdLabel($1, $2); $$ = $2 }
	;

/* "[[a]]" begins any statement but the null statement: "[[a]];" is a
   declaration. */
unlabeled_statement
	: expression_stmt { $$ = $1 }
	| other_statement { $$ = $1 }
	| STD_ATTR comma_expr ';'
		{ yylex.(*lexer).stdStatement($1); $$ = &Node{Pos: $<pos>2, Kind: KindExprStmt, Children: []*Node{$2}} }
	| STD_ATTR other_statement
		{ yylex.(*lexer).stdStatement($1); $$ = $2 }
	;

other_statement
	: compound_stmt   { $$ = $1 }
	| selection_stmt  { $$ = $1 }
	| iteration_stmt  { $$ = $1 }
	| for_stmt        { $$ = $1 }
	| do_while_stmt   { $$ = $1 }
	| switch_stmt     { $$ = $1 }
	| return_stmt     { $$ = $1 }
	| break_stmt      { $$ = $1 }
	| continue_stmt   { $$ = $1 }
	| goto_stmt       { $$ = $1 }
	| asm_stmt        { $$ = $1 }
	;

/* ── GCC asm: see asm.go ── */
asm_stmt
	: asm_template ')' ';'
		{ $$ = asmNode(yylex.(*lexer), $<pos>1, $1, true, nil, nil, nil) }
	| asm_template ':' asm_operands ')' ';'
		{ $$ = asmNode(yylex.(*lexer), $<pos>1, $1, false, $3, nil, nil) }
	| asm_template ':' asm_operands ':' asm_operands ')' ';'
		{ $$ = asmNode(yylex.(*lexer), $<pos>1, $1, false, $3, $5, nil) }
	| asm_template ':' asm_operands ':' asm_operands ':' asm_clobbers ')' ';'
		{ $$ = asmNode(yylex.(*lexer), $<pos>1, $1, false, $3, $5, $7) }
	| asm_template ':' asm_operands ':' asm_operands ':' asm_clobbers ':' asm_labels ')' ';'
		{ $$ = asmGoto(yylex.(*lexer), newAsmNode($<pos>1, $1, false, $3, $5, $7), $9) }
	| ASM_KW asm_qualifiers ';'
		{ yylex.(*lexer).Error("inline asm is not supported"); $$ = &Node{Kind: KindCompound} }
	;

/* Reduced without a lookahead token, so that asmTemplate can skip the operands. */
asm_template
	: ASM_KW asm_qualifiers '(' STRING_LIT  { yylex.(*lexer).asmTemplate($4, $2); $$ = $4 }
	;

/* The value tells whether goto is among them. */
asm_qualifiers
	: /* empty */               { $$ = false }
	| asm_qualifiers CONST
		{ $$ = $1; if qualifiers($2) != qualVolatile { yylex.(*lexer).Error("asm has a qualifier other than volatile, inline and goto") } }
	| asm_qualifiers INLINE_KW  { $$ = $1 }
	| asm_qualifiers GOTO
		{ $$ = true; if $1 { yylex.(*lexer).Error("duplicate asm qualifier 'goto'") } }
	;

/* A label may have the name of a type. */
asm_labels
	: asm_label_name                 { $$ = []*Node{$1} }
	| asm_labels ',' asm_label_name  { $$ = append($1, $3) }
	;

asm_label_name
	: ID        { $$ = asmLabelNode($<pos>1, $1) }
	| TYPENAME  { $$ = asmLabelNode($<pos>1, $1) }
	;

asm_operands
	: asm_operand_list { $$ = $1 }
	| /* empty */      { $$ = nil }
	;

asm_operand_list
	: asm_operand
		{ $$ = []*Node{$1} }
	| asm_operand_list ',' asm_operand
		{ $$ = append($1, $3) }
	;

asm_operand
	: STRING_LIT '(' comma_expr ')'
		{ $$ = asmOperand("", $1, $3); $$.Pos = $<pos>1 }
	| '[' ID ']' STRING_LIT '(' comma_expr ')'
		{ $$ = asmOperand($2, $4, $6); $$.Pos = $<pos>1 }
	;

asm_clobbers
	: asm_clobber_list { $$ = $1 }
	| /* empty */      { $$ = nil }
	;

asm_clobber_list
	: STRING_LIT                      { $$ = []*Node{{Name: $1}} }
	| asm_clobber_list ',' STRING_LIT { $$ = append($1, &Node{Name: $3}) }
	;

expression_stmt
	: comma_expr ';' { $$ = &Node{Pos: $<pos>1, Kind: KindExprStmt, Children: []*Node{$1}} }
	| ';'            { $$ = &Node{Pos: $<pos>1, Kind: KindExprStmt} }
	;

selection_stmt
	: IF '(' comma_expr ')' substatement %prec LOWER_THAN_ELSE
		{ yylex.(*lexer).endStmt()
		  $$ = &Node{Pos: $<pos>1, Kind: KindSelection, Children: []*Node{$3, $5}} }
	| IF '(' comma_expr ')' substatement ELSE substatement
		{ yylex.(*lexer).endStmt()
		  $$ = &Node{Pos: $<pos>1, Kind: KindSelection, Children: []*Node{$3, $5, $7}} }
	;

/* A selection or iteration statement is a block, and so is each of its
   substatements (C11 6.8.4p3, 6.8.5p5): see endStmt. */
substatement
	: statement_part statement  { yylex.(*lexer).endStmt(); $$ = yylex.(*lexer).partStatement($2) }
	;

iteration_stmt
	: WHILE '(' comma_expr ')' substatement
		{ yylex.(*lexer).endStmt()
		  $$ = &Node{Pos: $<pos>1, Kind: KindIteration, Children: []*Node{$3, $5}} }
	;

for_stmt
	: FOR '(' opt_expression ';' statement_part opt_expression ';' opt_expression ')' substatement
		{ yylex.(*lexer).endStmt()
		  $$ = &Node{Pos: $<pos>1, Kind: KindFor, Children: []*Node{yylex.(*lexer).firstClause($3), $6, $8, $10}} }
	/* C99: for (type var = init; cond; post) — variable declared in for-init */
	| FOR '(' for_declaration statement_part opt_expression ';' opt_expression ')' substatement
		{ yylex.(*lexer).endStmt()
		  init := &Node{Pos: $<pos>1, Kind: KindCompound, Children: $3}
		  $$ = &Node{Pos: $<pos>1, Kind: KindFor, Children: []*Node{yylex.(*lexer).firstClause(init), $5, $7, $9}} }
	;

for_declaration
	: declaration  { yylex.(*lexer).forDeclaration($<pos>1); $$ = $1 }
	;

do_while_stmt
	: DO substatement WHILE '(' comma_expr ')' ';'
		{ yylex.(*lexer).endStmt(); yylex.(*lexer).endStmt() // "while (...)" opened two
		  $$ = &Node{Pos: $<pos>1, Kind: KindDoWhile, Children: []*Node{$2, $5}} }
	;

switch_stmt
	: SWITCH '(' comma_expr ')' substatement
		{ yylex.(*lexer).endStmt()
		  $$ = &Node{Pos: $<pos>1, Kind: KindSwitch, Children: []*Node{$3, $5}} }
	;

goto_stmt
	: GOTO ID ';'
		{ $$ = &Node{Pos: $<pos>1, Kind: KindGoto, Name: $2} }
	| GOTO '*' comma_expr ';'
		{ yylex.(*lexer).gnuC($<pos>1, computedGoto); $$ = &Node{Pos: $<pos>1, Kind: KindIndirectGoto, Children: []*Node{$3}} }
	;

break_stmt
	: BREAK ';'
		{ $$ = &Node{Pos: $<pos>1, Kind: KindBreak} }
	;

continue_stmt
	: CONTINUE ';'
		{ $$ = &Node{Pos: $<pos>1, Kind: KindContinue} }
	;

opt_expression
	: comma_expr { $$ = $1 }
	| /* empty */ { $$ = nil }
	;

return_stmt
	: RETURN ';'
		{ $$ = &Node{Pos: $<pos>1, Kind: KindReturn} }
	| RETURN comma_expr ';'
		{ $$ = &Node{Pos: $<pos>1, Kind: KindReturn, Children: []*Node{$2}} }
	;

/* ── Expressions, layered as in C11 §6.5 ─────────────────────────────────
   "expression" is the assignment-expression (no top-level comma);
   "comma_expr" is the full expression. */
primary_expr
	: ID                  { yylex.(*lexer).inlineUse($1, $<pos>1); $$ = yylex.(*lexer).nameNode($1); $$.Pos = $<pos>1 }
	| NULLPTR             { $$ = nullptrNode($<pos>1) }
	| NUM                 { $$ = numNode($1, $<kind>1, $<flag>1); $$.Pos = $<pos>1 }
	| FNUM                { $$ = fnumNode($<pos>1, $1, $<kind>1); $$.Rounded = $<flag>1 }
	| IMAGNUM             { $$ = imaginaryNode($<pos>1, $1, $<ival>1, $<kind>1, $<flag>1) }
	| CHAR_LIT            { $$ = &Node{Pos: $<pos>1, Kind: KindCharLit, Val: $1, Type: TypeInt} }
	| STRING_LIT          { $$ = strLitNode($1, TypeKind($<ival>1)); $$.Pos = $<pos>1 }
	| '(' comma_expr ')'  { $$ = $2; $$.Parens = $$.Kind == KindVar }
	/* ── Statement expressions (GCC extension) ── */
	| '(' '{' block_item_list '}' ')'
		{ yylex.(*lexer).afterLabel($3, labelAtEnd); notes := yylex.(*lexer).endBlock($3); yylex.(*lexer).gnuC($<pos>1, statementExpr); $$ = &Node{Pos: $<pos>1, Kind: KindStmtExpr, Children: $3, Notes: notes} }
	| GENERIC '(' expression ',' generic_assoc_list ')'
		{ $$ = &Node{Pos: $<pos>1, Kind: KindGeneric, Children: append([]*Node{$3}, $5...)} }
	| VA_ARG '(' expression ',' type_name ')'
		{ $$ = yylex.(*lexer).vaArg($<pos>1, $3, $5) }
	| CONVERTVECTOR '(' expression ',' type_name ')'
		{ $$ = convertVectorNode($<pos>1, $3, $5) }
	| TYPES_COMPATIBLE '(' type_name ',' type_name ')'
		{ $$ = &Node{Pos: $<pos>1, Kind: KindTypesCompatible, Children: []*Node{$3.operand(), $5.operand()}} }
	| HAS_ATTRIBUTE '(' attributed ',' { yylex.(*lexer).attrQuery() } ')'
		{ $$ = yylex.(*lexer).hasAttr($<pos>1, $3) }
	| OFFSETOF '(' offsetof_member ')'
		{ $$ = offsetofNode($<pos>1, $3) }
	;

/* What follows it is not C, and is read by the lexer: hasattr.go. */
attributed
	: expression  { $$ = $1 }
	| type_name   { $$ = $1.operand(); $$.CT = $1.CT }
	;

/* The type is part of it, so that the member is built around it. */
offsetof_member
	: type_name ',' member_name
		{ $$ = memberNode($<pos>3, yylex.(*lexer).offsetofBase($<pos>1, $1), $3) }
	| offsetof_member '.' member_name
		{ $$ = memberNode($<pos>2, $1, $3) }
	| offsetof_member ARROW member_name /* of the first element of an array */
		{ $$ = memberNode($<pos>2, indexNode($<pos>2, $1, &Node{Pos: $<pos>2, Kind: KindNum, Type: TypeInt}), $3) }
	| offsetof_member '[' comma_expr ']'
		{ $$ = indexNode($<pos>2, $1, $3) }
	;

postfix_expr
	: primary_expr
		{ $$ = $1 }
	| postfix_expr '[' comma_expr ']'
		{ $$ = indexNode($<pos>2, $1, $3) }
	| postfix_expr '(' args ')'
		{ $$ = callNode($1, $3) }
	| postfix_expr ARROW member_name
		{ $$ = &Node{Pos: $<pos>2, Kind: KindFieldAccess, Op: "->", Name: $3, Children: []*Node{$1}} }
	| postfix_expr '.' member_name
		{ $$ = &Node{Pos: $<pos>2, Kind: KindFieldAccess, Op: ".", Name: $3, Children: []*Node{$1}} }
	| postfix_expr INC
		{ $$ = &Node{Pos: $<pos>2, Kind: KindPostInc, Children: []*Node{$1}} }
	| postfix_expr DEC
		{ $$ = &Node{Pos: $<pos>2, Kind: KindPostDec, Children: []*Node{$1}} }
	/* ── Compound literals (C99 §6.5.2.5) ── */
	| '(' storage_type_name ')' '{' init_list '}'
		{ $$ = compoundLitNode(yylex.(*lexer).literalType($2), $5); $$.Pos = $<pos>1; $$ = yylex.(*lexer).literalSizes($2, $$) }
	| '(' storage_type_name ')' '{' init_list ',' '}'
		{ $$ = compoundLitNode(yylex.(*lexer).literalType($2), $5); $$.Pos = $<pos>1; $$ = yylex.(*lexer).literalSizes($2, $$) }
	| '(' storage_type_name ')' '{' '}'
		{ yylex.(*lexer).gnuC($<pos>4, emptyBraces); $$ = compoundLitNode(yylex.(*lexer).literalType($2), nil); $$.Pos = $<pos>1; $$ = yylex.(*lexer).literalSizes($2, $$) }
	;

unary_expr
	: postfix_expr        { $$ = $1 }
	| INC unary_expr      { $$ = &Node{Pos: $<pos>1, Kind: KindPreInc, Children: []*Node{$2}} }
	| DEC unary_expr      { $$ = &Node{Pos: $<pos>1, Kind: KindPreDec, Children: []*Node{$2}} }
	| '&' cast_expr       { $$ = &Node{Pos: $<pos>1, Kind: KindAddrOf, Children: []*Node{$2}} }
	| '*' cast_expr       { $$ = &Node{Pos: $<pos>1, Kind: KindDeref, Children: []*Node{$2}} }
	| '+' cast_expr       { $$ = &Node{Pos: $<pos>1, Kind: KindUnary, Op: "+", Children: []*Node{$2}} }
	| '-' cast_expr       { $$ = &Node{Pos: $<pos>1, Kind: KindUnary, Op: "-", Children: []*Node{$2}} }
	| '~' cast_expr       { $$ = &Node{Pos: $<pos>1, Kind: KindUnary, Op: "~", Children: []*Node{$2}} }
	| '!' cast_expr       { $$ = &Node{Pos: $<pos>1, Kind: KindUnary, Op: "!", Children: []*Node{$2}} }
	| PARTOP cast_expr    { $$ = &Node{Pos: $<pos>1, Kind: KindUnary, Op: $1, Children: []*Node{$2}} }
	| EXTENSION cast_expr { $$ = yylex.(*lexer).extended([]*Node{$2})[0] }
	| ANDAND ID           { yylex.(*lexer).gnuC($<pos>1, labelAddress); $$ = &Node{Pos: $<pos>1, Kind: KindLabelAddr, Name: $2, Type: TypePtr} }
	| SIZEOF unary_expr   { yylex.(*lexer).notEvaluated($<ival>1); $$ = &Node{Pos: $<pos>1, Kind: KindSizeof, Children: []*Node{$2}} }
	| SIZEOF '(' storage_type_name ')'
		{ $$ = yylex.(*lexer).sizeofSizes($3, $<ival>1, yylex.(*lexer).sizeNode(yylex.(*lexer).plainType($3, "'sizeof'"), KindSizeof)); $$.Pos = $<pos>1 }
	| ALIGNOF unary_expr  { yylex.(*lexer).alignofOperand($<pos>1, $<sval>1, $<ival>1); $$ = &Node{Pos: $<pos>1, Kind: KindAlignof, Children: []*Node{$2}} }
	| ALIGNOF '(' storage_type_name ')'
		{ yylex.(*lexer).notEvaluated($<ival>1); $$ = yylex.(*lexer).sizeNode(yylex.(*lexer).plainType($3, "'_Alignof'"), KindAlignof); $$.Pos = $<pos>1 }
	;

cast_expr
	: unary_expr          { $$ = $1 }
	| '(' storage_type_name ')' cast_expr
		{ $$ = yylex.(*lexer).castType(yylex.(*lexer).castName($2, $4)).node(KindCast); $$.Children = []*Node{$4}; $$ = yylex.(*lexer).withSizes($2, $$); $$.Pos = $<pos>1 }
	;

term
	: cast_expr                              { $$ = $1 }
	| term '*' cast_expr                     { $$ = binNode($<pos>2, "*", $1, $3) }
	| term '/' cast_expr                     { $$ = binNode($<pos>2, "/", $1, $3) }
	| term '%' cast_expr                     { $$ = binNode($<pos>2, "%", $1, $3) }
	;

additive_expression
	: term                                   { $$ = $1 }
	| additive_expression '+' term           { $$ = binNode($<pos>2, "+", $1, $3) }
	| additive_expression '-' term           { $$ = binNode($<pos>2, "-", $1, $3) }
	;

shift_expression
	: additive_expression                    { $$ = $1 }
	| shift_expression LSHIFT additive_expression  { $$ = binNode($<pos>2, "<<", $1, $3) }
	| shift_expression RSHIFT additive_expression  { $$ = binNode($<pos>2, ">>", $1, $3) }
	;

relational_expression
	: shift_expression                       { $$ = $1 }
	| relational_expression '<' shift_expression   { $$ = binNode($<pos>2, "<", $1, $3) }
	| relational_expression '>' shift_expression   { $$ = binNode($<pos>2, ">", $1, $3) }
	| relational_expression LE shift_expression    { $$ = binNode($<pos>2, "<=", $1, $3) }
	| relational_expression GE shift_expression    { $$ = binNode($<pos>2, ">=", $1, $3) }
	;

equality_expression
	: relational_expression                  { $$ = $1 }
	| equality_expression EQ relational_expression { $$ = binNode($<pos>2, "==", $1, $3) }
	| equality_expression NE relational_expression { $$ = binNode($<pos>2, "!=", $1, $3) }
	;

bitand_expression
	: equality_expression                    { $$ = $1 }
	| bitand_expression '&' equality_expression    { $$ = binNode($<pos>2, "&", $1, $3) }
	;

bitxor_expression
	: bitand_expression                      { $$ = $1 }
	| bitxor_expression '^' bitand_expression      { $$ = binNode($<pos>2, "^", $1, $3) }
	;

bitor_expression
	: bitxor_expression                      { $$ = $1 }
	| bitor_expression '|' bitxor_expression       { $$ = binNode($<pos>2, "|", $1, $3) }
	;

logical_and_expression
	: bitor_expression                       { $$ = $1 }
	| logical_and_expression ANDAND bitor_expression
		{ $$ = &Node{Pos: $<pos>2, Kind: KindLogAnd, Children: []*Node{$1, $3}} }
	;

logical_or_expression
	: logical_and_expression                 { $$ = $1 }
	| logical_or_expression OROR logical_and_expression
		{ $$ = &Node{Pos: $<pos>2, Kind: KindLogOr, Children: []*Node{$1, $3}} }
	;

ternary_expression
	: logical_or_expression                  { $$ = $1 }
	| logical_or_expression QUESTION comma_expr ':' ternary_expression
		{ $$ = &Node{Pos: $<pos>2, Kind: KindTernary, Children: []*Node{$1, $3, $5}} }
	| logical_or_expression QUESTION ':' ternary_expression
		{ yylex.(*lexer).gnuC($<pos>2, omittedOperand)
		  $$ = &Node{Pos: $<pos>2, Kind: KindTernary, Children: []*Node{$1, {Pos: $<pos>2, Kind: KindCondValue}, $4}} }
	;

expression
	: ternary_expression                     { $$ = $1 }
	| unary_expr '=' expression
		{ $$ = &Node{Pos: $<pos>2, Kind: KindAssign, Children: []*Node{$1, $3}} }
	| unary_expr assignop expression
		{ $$ = &Node{Pos: $<pos>2, Kind: KindCompoundAssign, Op: $2, Children: []*Node{$1, $3}} }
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
		{ $$ = &Node{Pos: $<pos>2, Kind: KindCommaExpr, Children: []*Node{$1, $3}} }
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

enum_list
	: enumerator                { $$ = []*Node{$1} }
	| enum_list ',' enumerator  { $$ = append($1, $3) }
	;

enumerator
	: ID                    { $$ = yylex.(*lexer).enumerator($1, yylex.(*lexer).enumNext, false) }
	| ID '=' const_int_expr { $$ = yylex.(*lexer).enumerator($1, enumValue{$3, yylex.(*lexer).folded}, true) }
	| ID STD_ATTR
		{ yylex.(*lexer).stdEnumerator($1, $2); $$ = yylex.(*lexer).enumerator($1, yylex.(*lexer).enumNext, false) }
	| ID STD_ATTR '=' const_int_expr
		{ yylex.(*lexer).stdEnumerator($1, $2); $$ = yylex.(*lexer).enumerator($1, enumValue{$4, yylex.(*lexer).folded}, true) }
	;

/* Integer constant expression, folded here with the declarations seen so far. */
const_int_expr
	: ternary_expression  { $$ = yylex.(*lexer).constIntExpr($1) }
	;

%%
