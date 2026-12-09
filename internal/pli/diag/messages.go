package diag

// kind is one entry of the message table: a message's severity and the
// format of its text (fmt's verbs, filled in from Report's arguments).
type kind struct {
	Severity Severity
	Format   string
}

// messages is every message the compiler can report, by identifier. The
// identifiers and wording are govax's own (docs/planning/PHASE-119 - PLI
// support.md, Decision 16): a short identifier and lowercase text, in the
// style of VMS's messages. Each phase adds the messages its passes need.
var messages = map[string]kind{
	// NOTIMPL is a statement or feature the compiler recognizes but can't
	// compile yet. It is an error, so a program using it never runs with
	// the feature silently missing (Decision 1).
	"NOTIMPL": {Error, "%s is not implemented"},

	// COMPILERBUG is a mistake in the compiler itself, found after
	// semantic analysis accepted the program: a pass met something it
	// can't handle, or the IR's Check found a routine malformed. It is
	// fatal, so no wrong code is written (internal/pli's lowerProgram).
	"COMPILERBUG": {Fatal, "the compiler failed on this program (%s) - report it as a govax problem"},
	"ERRLIMIT":    {Fatal, "the compilation stopped at the /ERROR_LIMIT of %d errors and warnings"},

	// The source pass's messages (internal/pli/source). An unclosed
	// comment or string is reported at its start, which is where the
	// mistake most likely is.
	"UNCLOSEDCOMMENT": {Error, "this comment has no closing */ before the end of %s"},
	"UNCLOSEDSTRING":  {Error, "this string constant has no closing apostrophe before the end of %s"},

	// BADINCLUDE is a %INCLUDE statement of neither of its forms
	// (internal/pli/prep, as are the other INCL messages).
	"BADINCLUDE": {Error, "a %%INCLUDE statement must be %%INCLUDE 'file'; or %%INCLUDE module;"},

	// INCLOPEN is a %INCLUDE file that can't be read, and INCLDEPTH
	// %INCLUDE files nested too deeply (most likely a file that includes
	// itself). Both are fatal: "If PL/I cannot locate a specified file or
	// module, it issues a fatal error message and terminates the
	// compilation" (the 1983 manual's 7.4.3).
	"INCLOPEN":  {Fatal, "can't read the %%INCLUDE file '%s': %s"},
	"INCLDEPTH": {Fatal, "the %%INCLUDE files are nested more than %d deep"},

	// INCLMODULE is a %INCLUDE module; in none of the text libraries
	// searched (VAX-11 PL/I's LIBLOOKUP), and INCLLIBRARY a library that
	// couldn't be read in the search, or isn't a text library (its
	// LIBERROR). Both are fatal, as the manual's are.
	"INCLMODULE":  {Fatal, "no text library searched has the %%INCLUDE module %s"},
	"INCLLIBRARY": {Fatal, "can't search for the %%INCLUDE module %s: %s"},

	// The lexer's messages (internal/pli/lex), each about the character or
	// token where the problem starts.
	"BADCHAR":   {Error, "the character %s begins no PL/I token"},
	"NAMELONG":  {Error, "the identifier %s is longer than %d characters"},
	"BADNUMBER": {Error, "%s is no constant: a number can't run into a name"},
	"BITDIGIT":  {Error, "%s isn't a digit of a B%d bit-string constant"},
	"BITLONG":   {Error, "a bit-string constant may have at most %d characters between its apostrophes"},

	// IBM's hexadecimal constants, a govax extension.
	"HEXODD":    {Error, "'%s'X has an odd number of hexadecimal digits: each character takes two"},
	"HEXLONG":   {Error, "'%s'XN must have 1 to 8 hexadecimal digits, a FIXED BINARY(31) value"},
	"REPEATBIG": {Error, "the replication factor %s is larger than %d"},

	// The preprocessor's messages (internal/pli/prep). REPLFORM is a
	// %REPLACE statement of the wrong form, REPLKEYWORD one naming a
	// keyword (PHASE-121's A.7).
	"REPLFORM":    {Error, "a %%REPLACE statement must be %%REPLACE identifier BY constant;"},
	"REPLKEYWORD": {Error, "%s is a keyword of PL/I, which %%REPLACE can't replace (20.2.3.19)"},

	// The preprocessor's statements, variables, and expressions
	// (PHASE-122's A.11; the identifiers and texts govax's).
	"PREPSTMT":     {Error, "%s begins no preprocessor statement"},
	"PREPATTR":     {Error, "a preprocessor variable is FIXED, CHARACTER, or BIT, with no precision or length, so %s isn't allowed (20.2.3.5)"},
	"PREPDUP":      {Error, "%s is already declared as a preprocessor %s, at line %d"},
	"PREPUNDECL":   {Error, "%s is no preprocessor variable or %%REPLACE name%s"},
	"PREPREPLACE":  {Error, "%s can't be both a %%REPLACE name and a preprocessor variable (20.2.3.19)"},
	"PREPNOTFUNC":  {Error, "%s is a preprocessor variable, which takes no arguments"},
	"PREPBARE":     {Error, "%s is a preprocessor built-in function, written with its arguments in parentheses, as %[1]s()"},
	"PREPARGS":     {Error, "the preprocessor built-in function %s takes %s, not %d"},
	"PREPARGVALUE": {Error, "the argument of %s must be %s"},
	"PREPEXPR":     {Error, "a preprocessor expression has no %s"},
	"PREPLONG":     {Error, "this string would be %s long, longer than the preprocessor limit of %d"},
	"PREPSUBSTR":   {Error, "the position %d and length %d given SUBSTR don't lie within its string, of length %d"},
	"PREPPOWER":    {Error, "preprocessor arithmetic is in integers, and has no value for %s ** %s"},
	"PREPTRUNC":    {Warning, "%s is cut to %d %s"},

	// %IF, %DO, %GOTO, and labels (PHASE-122's A.5).
	"PREPACTION": {Error, "%s can't be the action of %%IF (20.2.3.12)"},
	"PREPTHEN":   {Error, "this %%THEN belongs to no %%IF statement"},
	"PREPELSE":   {Error, "this %%ELSE follows no %%THEN action of a %%IF statement"},
	"PREPDOLOOP": {Error, "a preprocessor %%DO group doesn't loop, so it takes no loop control (20.2.3.7)"},
	"PREPEND":    {Error, "this %%END has no %%DO group to end"},
	"PREPOPEN":   {Error, "this %s has no %%END before the end of the program"},
	"PREPGOTO":   {Error, "%%GOTO can't reach %s: %s"},

	// Replacement: %ACTIVATE, %DEACTIVATE, and values in program text
	// (PHASE-122's A.6).
	"PREPIMPLICIT": {Warning, "%s is no preprocessor variable, so %%ACTIVATE declares it one, FIXED (20.2.3.3)"},
	"PREPRESCAN":   {Error, "%s is given both RESCAN and NORESCAN"},
	"PREPVALUE":    {Error, "the value of %s can't be put in the program: it has %s"},
	"PREPDEPTH":    {Error, "%s goes more than %d %s deep"},

	// Preprocessor procedures (PHASE-122's A.7).
	"PREPPROCNAME": {Error, "a preprocessor procedure is named by its label, as %%name: PROCEDURE (20.2.3.18)"},
	"PREPRETURNS":  {Error, "the preprocessor procedure %s must say what it returns: RETURNS(CHARACTER), RETURNS(FIXED), or RETURNS(BIT) (20.2.3.18)"},
	"PREPNEST":     {Error, "preprocessor procedures don't nest, so %s can't be defined inside %s (20.2.3.18)"},
	"PREPINPROC":   {Error, "the body of a preprocessor procedure can't hold a %s statement"},
	"PREPRETURN":   {Error, "%%RETURN stands only in a preprocessor procedure (20.2.3.20)"},
	"PREPNORETURN": {Error, "the preprocessor procedure %s ended without a RETURN statement, so returns %s"},
	"PREPKEYWORD":  {Error, "the keyword argument %s of %s %s"},
	"PREPSTEPS":    {Error, "the preprocessor has run %d statements in its procedures, its limit - %s may call itself without end"},

	// The user's own messages, %INFORM, %WARN, %ERROR, and %FATAL (the
	// 1983 manual's 20.2.3.9, 10, 14, 23): VAX-11 PL/I's own identifier
	// and form, %PLIG-F-USERDIAG, text (3.5), the severity the statement's
	// (List.ReportAs), the text the user's. NOCDD is %DICTIONARY: govax has
	// no Common Data Dictionary (PHASE-122's A.3).
	"USERDIAG": {Informational, "%s"},
	"NOCDD":    {Error, "govax has no Common Data Dictionary, so %%DICTIONARY can't be obeyed"},

	// The run-time conditions the preprocessor's arithmetic and
	// conversions would raise, as messages at compile time.
	"FIXEDOVERFLOW": {Error, "the preprocessor value %s has more than 10 digits (FIXEDOVERFLOW)"},
	"ZERODIVIDE":    {Error, "the preprocessor divides by zero here (ZERODIVIDE)"},
	"CONVERSION":    {Error, "the preprocessor can't convert '%s' to %s (CONVERSION)"},

	// The parser's messages (internal/pli/parse). EXPECTED is any token
	// the grammar doesn't allow where it stands, naming what would do.
	"EXPECTED":    {Error, "%s is expected here, not %s"},
	"UNKNOWNSTMT": {Error, "%s begins no PL/I statement"},
	"MULTILABEL":  {Error, "a statement may have only one label, and %s is a second"},
	"NOPROCNAME":  {Error, "a PROCEDURE statement must have a label, the procedure's name"},
	"STRAYELSE":   {Error, "this ELSE follows no THEN action of an IF statement"},
	"BADACTION":   {Error, "%s statement can't be the action of %s"},
	"ACTIONLABEL": {Error, "the action of %s can't have a label"},

	// The END messages. VAX-11 PL/I has no multiple closure (the 1983
	// manual's 14.3): an END's name must be the label of the one group it
	// ends.
	"ENDNAME":    {Error, "this END names %s, but the %s it ends is labeled %s"},
	"ENDNOLABEL": {Error, "this END names %s, but the %s it ends has no label"},
	"NOEND":      {Error, "this %s has no END before the end of the program"},
	"STRAYEND":   {Error, "this END has no DO, BEGIN, SELECT, or PROCEDURE to end"},

	// LEFTOUT is a form another PL/I has and VAX-11 PL/I doesn't: neither
	// of its manuals describes it (PHASE-121's A.2 and its review). It is
	// an error, not NOTIMPL: it isn't coming.
	"LEFTOUT": {Error, "%s isn't part of VAX-11 PL/I"},

	// Conditions (15.1 to 15.3). CNDNAMEVAL, NOTINTVAL, and RETURNON are
	// the User's Guide's; CONDNAME, CONDFILE, and CONDVALUE govax's.
	"CONDNAME":   {Error, "%s isn't a condition name of VAX-11 PL/I (Table 15-1)"},
	"CNDNAMEVAL": {Error, "a parenthesized name or value is not valid with the %s condition (15.1.4)"},
	"CONDFILE":   {Error, "the %s condition needs a file reference in parentheses (15.1.4)"},
	"CONDVALUE":  {Error, "the VAXCONDITION condition needs a condition value in parentheses (15.1.4)"},
	"NOTINTVAL":  {Warning, "a noninteger value is given as a VAXCONDITION value, and is converted to an integer"},
	"RETURNON":   {Error, "a RETURN statement is not allowed in an ON-unit (15.1.1)"},

	// The SELECT group's messages (14.5): a group holds WHEN clauses, then
	// at most one OTHERWISE, then its END.
	"STRAYWHEN":   {Error, "this %s clause stands in no SELECT group"},
	"SELECTITEM":  {Error, "a SELECT group holds only WHEN and OTHERWISE clauses"},
	"WHENLABEL":   {Error, "a WHEN or OTHERWISE clause can't have a label"},
	"SELECTORDER": {Error, "this %s clause follows the OTHERWISE of the SELECT group, which must be last"},

	// Semantic analysis's messages (internal/pli/sema), about names,
	// declarations, and values. IMPLICIT and DEFAULTED are the 1983
	// manual's 11.1.1: a name never declared, or declared with no data
	// type, is FIXED BINARY(31), "and the compiler issues a warning
	// message".
	"IMPLICIT":     {Warning, "%s is used but never declared, and is FIXED BINARY(31) AUTOMATIC"},
	"DEFAULTED":    {Warning, "%s is declared with no data type, and is FIXED BINARY(31)"},
	"DUPDECL":      {Error, "%s is already declared at line %d"},
	"DUPLABEL":     {Error, "the label %s is already used at line %d"},
	"BADPRECISION": {Error, "the precision of %s must be an integer constant from 1 to %d"},
	"BADLENGTH":    {Error, "the %s length of %s must be an integer constant from 0 to %d"},
	"TOOMANYINIT":  {Error, "%s is a scalar, which takes one INITIAL value, not %d"},
	"INITCOUNT":    {Error, "%s has %d elements, but its INITIAL list gives %d values"},
	"INITFACTOR":   {Error, "an INITIAL iteration factor must be a nonnegative integer, not %s"},
	"INITSTATIC":   {Error, "%s is STATIC, so each INITIAL %s must be a constant (11.1.5)"},
	"INITLOCAL":    {Error, "%s is declared in the same block as %s, so its INITIAL list can't use it (11.1.5)"},
	"OUTSIDE":      {Error, "this statement stands outside every procedure"},
	"NOTVARIABLE":  {Error, "%s is %s, not a variable, and can't be assigned a value"},
	"DUPOPTION":    {Error, "the %s option is given twice in this %s statement"},
	"BADOPTION":    {Error, "%s is no option of the %s statement"},
	"NOARG":        {Error, "the %s option takes nothing in parentheses"},
	"ONEARG":       {Error, "the %s option takes one expression in parentheses"},
	"NOFILE":       {Error, "the %s statement must name its file, with FILE(...)"},
	"ENTRYPLACE":   {Error, "an ENTRY statement can't stand in %s (13.1.1.1)"},
	"FORMATLABEL":  {Error, "a FORMAT statement must have a label (17.1.3)"},
	"BADSKIP":      {Error, "the count of SKIP(%s) must be from 0 to 32767, and 0 only for a print file (17.1.2.1)"},
	"STARVALUE":    {Error, "* stands only as an argument or a bound, not as a value"},

	// Blocks and scope (sema's scope.go, PHASE-121's A.4).
	"ENTRYDECL":     {Error, "%s is the name of the procedure at line %d, and can't also be declared in the block holding it (13.1.8.1)"},
	"EXTDIFFER":     {Error, "the EXTERNAL name %s is %s at line %d, and can't be %s here (9.4)"},
	"PARAMIMPLICIT": {Warning, "the parameter %s is never declared, and is FIXED BINARY(31)"},
	"NOTPARAM":      {Error, "the parameter %s is declared as %s"},
	"BADLABELSUB":   {Error, "the subscript of a label must be an integer constant (14.6.1)"},
	"LABELSUB":      {Error, "the label of %s statement can't have a subscript (14.6.1)"},
	"DUPLABELELEM":  {Error, "the label %s(%d) is already used"},
	"OUTSIDEAUTO":   {Error, "%s is declared outside every procedure, where it can't be AUTOMATIC (11.1.4)"},
	"FILEUNDECL":    {Error, "the file %s is never declared: every file but SYSIN and SYSPRINT must be (16.1.1)"},
	"NOTFILE":       {Error, "%s is %s, not a file"},
	"FILEEXPR":      {Error, "a file is wanted here, not a value of type %s (16.1.1)"},
	"OPENCONFLICT":  {Error, "an OPEN can't give %s: they conflict (16.1.2.1)"},
	"OPTIONTYPE":    {Error, "the value of %s must be %s, not %s"},
	"NOTINPUT":      {Error, "a GET can't assign a value to a target of type %s (17.1.1.1)"},
	"NOTOUTPUT":     {Error, "a PUT can't write a value of type %s: only computational values convert to characters (17.1.2.4)"},
	"FORMATARGS":    {Error, "the %s format item takes %s (Table 17-1)"},
	"FORMATINPUT":   {Error, "the %s format item is for output only, not in a GET (Table 17-1)"},
	"FORMATWIDTH":   {Error, "the %s format item needs its width in a GET (Table 17-1)"},
	"FORMATSTRING":  {Error, "with STRING the only control format item is X, not %s (17.3.1)"},
	"NOTFORMAT":     {Error, "%s is not the label of a FORMAT statement (17.1.3)"},
	"FORMATBLOCK":   {Error, "the FORMAT statement %s must be in the block of the R item that names it"},
	"FORMATCYCLE":   {Error, "the remote format item R(%s) leads back to its own FORMAT statement"},
	"STRINGOPTION":  {Error, "the %s option can't be given with STRING in a %s statement (17.1.1.1, 17.1.2.1)"},
	"NOTPRINTFILE":  {Error, "the PAGE and LINE options need a print file, and %s is declared as one that can't be (17.1.2.1)"},
	"STREAMMODE":    {Error, "a %s statement takes only one of the LIST, EDIT, and DATA options"},

	// GET DATA's and PUT DATA's messages (sema's datadirected.go,
	// PHASE-134's A.2), govax's extension from IBM's PL/I: what a data
	// list's item may be.
	"DATAITEM":      {Error, "a DATA item must name a variable, not %s"},
	"DATATYPE":      {Error, "only computational values move in GET DATA and PUT DATA, not %s, of type %s"},
	"DATASUBSCRIPT": {Error, "a GET DATA item can't have subscripts: the input names the elements it assigns"},
	"DATAELEMENT":   {Error, "a subscripted PUT DATA item must be one element of an array of scalars"},
	"DATALOCATOR":   {Error, "a DATA item can't be pointer-qualified (->): name the variable itself"},
	"DATAREPEAT":    {Error, "a GET DATA can't have a repetitive item"},
	"DATADEFINED":   {Error, "the DEFINED variable %s can't be a DATA item: only a character string or picture defined on a whole variable at a constant POSITION can"},
	"DATABASED":     {Error, "the BASED variable %s can't be a DATA item: its declared locator must be a pointer that isn't itself DEFINED or found through one"},

	// The record statements' messages (sema's record.go, PHASE-129's
	// A.18): options a statement needs, or that can't go together; a
	// variable INTO, FROM, or KEYTO can't use; and a statement the file's
	// declaration rules out (Table 18-1).
	"RECORDNEEDS":  {Error, "a %s statement needs %s (%s)"},
	"RECORDCOMBO":  {Error, "the %s and %s options can't both be given in a %s statement (18.1)"},
	"RECORDTARGET": {Error, "the variable of the %s option must be %s (18.1)"},
	"RECORDSTREAM": {Error, "%s is declared a stream file, which a %s statement can't use (Table 18-1)"},
	"RECORDACCESS": {Error, "a %s statement can't use %s, which is declared %s (Table 18-1)"},

	// ENVIRONMENT's messages (sema's environment.go, PHASE-129's A.7):
	// an option VAX-11 PL/I hasn't, given twice, or one CLOSE doesn't
	// take; an integer out of its range; a declaration's value that isn't
	// a constant or a static variable; a protection's letters; and two
	// options that conflict.
	"ENVOPTION":   {Error, "%s is no ENVIRONMENT option of VAX-11 PL/I (Table 16-4)"},
	"ENVTWICE":    {Error, "the ENVIRONMENT option %s is given twice"},
	"ENVCLOSE":    {Error, "the ENVIRONMENT of a CLOSE takes only BATCH, DELETE, REWIND_ON_CLOSE, SPOOL, and TRUNCATE, not %s (16.1.3)"},
	"ENVRANGE":    {Error, "the ENVIRONMENT option %s must be from %d to %d"},
	"ENVEXPR":     {Error, "in a declaration, the ENVIRONMENT option %s must be %s"},
	"ENVPROT":     {Error, "the ENVIRONMENT option %s takes one to four of the letters R, W, E, and D, not '%s'"},
	"ENVCONFLICT": {Error, "the ENVIRONMENT options %s and %s conflict (chapter 6 of the User's Guide)"},
	"UNDECLCALL":  {Error, "%s is never declared: an entry must be declared ENTRY to be called (13.2)"},
	"UNDECLAPPLY": {Error, "%s is never declared: an array, or an entry, must be declared to take arguments"},
	"NOTENTRY":    {Error, "%s is %s, not an entry, and can't be called"},
	"NOTARRAY":    {Error, "%s is a scalar variable, which takes no subscripts"},
	"NOTBUILTIN":  {Error, "%s is no built-in function or subroutine of VAX-11 PL/I"},
	"BUILTINCALL": {Error, "%s is a built-in subroutine, invoked only by CALL"},
	"BUILTINFUNC": {Error, "%s is a built-in function, not a subroutine, and can't be called"},
	"NOPOINTER":   {Error, "%s, the pointer a BASED variable is located by, is never declared: declare it POINTER"},

	// The attribute sets' messages (sema's attrs.go, PHASE-121's A.5).
	// ATTRTWICE and ATTRCONFLICT are a field of the set filled twice, by
	// the same word or by two; NOTATTR is a word Table 7-3 doesn't have;
	// ATTRFORM is a word followed by what it doesn't take.
	"ATTRTWICE":    {Error, "%s is given %s twice"},
	"ATTRCONFLICT": {Error, "%s can't be both %s and %s"},
	"NOTATTR":      {Error, "%s is no attribute of VAX-11 PL/I"},
	"ATTRFORM":     {Error, "the %s attribute %s"},

	// Completing the sets (sema's complete.go, A.5): the conflict table's
	// two kinds of rule (ATTRCONFLICT for two words, ATTRNOTHERE for a word
	// a parameter or descriptor can't have, ATTRNEEDS for a word without
	// its companion), the precisions' and lengths' ranges (8.2.5, 8.3,
	// 8.4), and EXTERNAL names' agreement (9.4).
	"ATTRNOTHERE": {Error, "%s can't be %s"},
	"ATTRNEEDS":   {Error, "%s is given %s, which needs %s"},
	"BADSCALE":    {Error, "the scale factor of %s must be an integer constant from %d to %d"},
	"FLOATSCALE":  {Error, "%s is FLOAT, which takes no scale factor (8.2.5)"},
	"STAREXTENT":  {Error, "%s can't have the extent *: only a parameter or a descriptor can"},
	"EXTENTCONST": {Error, "the length of %s must be %s, since it is %s"},
	"EXTDISAGREE": {Error, "the EXTERNAL name %s is %s at line %d, and must be the same here, not %s (9.4)"},
	"EXTINITIAL":  {Error, "the EXTERNAL name %s must have the same INITIAL values as at line %d (9.4)"},

	// Arrays (sema's arrays.go, PHASE-121's A.6, the 1983 manual's 10.1):
	// a declaration's bounds, its subscripts, and assigning a whole array.
	"TOOMANYDIMS": {Error, "%s has %d dimensions, and an array has at most 8 (10.1.1)"},
	"STARBOUNDS":  {Error, "%s can't have the bound *: only a parameter or a descriptor can (10.1.1)"},
	"STARALL":     {Error, "every bound of %s must be * if one is (10.1.1)"},
	"BADBOUND":    {Error, "a bound of %s must be an integer"},
	"BOUNDORDER":  {Error, "dimension %d of %s has the lower bound %d, greater than its upper bound, %d (10.1.1)"},
	"BOUNDCONST":  {Error, "the bounds of %s must be %s, since it is %s (10.1.1)"},
	"BOUNDLOCAL":  {Error, "a bound of %s uses %s, which is declared in the same block (10.1.1)"},
	"ARRAYBIG":    {Error, "%s would take %s bytes, more than any variable can"},
	"SUBSCRIPTS":  {Error, "%s has %d dimension(s), but is given %d subscript(s) (10.1.2)"},
	"SUBRANGE":    {Error, "the subscript %s is outside dimension %d of %s, whose bounds are %d:%d"},
	"ARRAYSCALAR": {Error, "%s is an array, and stands here only with subscripts"},
	"ARRAYASSIGN": {Error, "the array %s can be assigned only to an array with the same type and bounds (10.1.4)"},

	// Structures (sema's structures.go and refs.go, PHASE-121's A.7, the
	// 1983 manual's 10.2): level numbers, the attributes a structure and a
	// member may have, LIKE and UNION, qualified references, and assigning
	// whole structures. DUPMEMBER and LIKEMEMBERS are govax's rules where
	// the manual is silent (A.7).
	"DESCLEVEL":     {Error, "parameter %d of %s starts with the level number %d: the descriptor of a structure starts at level 1 (13.1.8.1)"},
	"NOLEVELONE":    {Error, "%s has the level number %d, but no level-1 structure is being declared before it in this DECLARE statement (10.2.1)"},
	"LEVELBIG":      {Error, "the level number %d of %s is larger than 32767 (10.2.1)"},
	"DEEPSTRUCT":    {Error, "%s is at logical level %d of its structure, and the deepest is %d (10.2.1)"},
	"DUPMEMBER":     {Error, "%s is already a member of %s, at line %d"},
	"STRUCTATTR":    {Error, "%s is a structure, and can't be given %s (10.2.1)"},
	"MEMBERATTR":    {Error, "%s is a member of a structure, and can't be given %s (10.2.1)"},
	"UNIONSCALAR":   {Error, "%s is given UNION, but only a structure with members can be a union (10.2.2.3)"},
	"LIKELEVEL":     {Error, "%s is given LIKE, which needs a level number before the name (10.2.2.1)"},
	"LIKEREF":       {Error, "the LIKE attribute of %s must name a structure, without subscripts (10.2.2.1)"},
	"LIKEUNDECL":    {Error, "%s, which %s is LIKE, is never declared (10.2.2.1)"},
	"LIKENOTSTRUCT": {Error, "%s, which %s is LIKE, is %s, not a structure (10.2.2.1)"},
	"LIKEMEMBERS":   {Error, "%s is LIKE %s, and can't also have members of its own"},
	"LIKECYCLE":     {Error, "%s is LIKE %s, which is or contains %s itself"},
	"LIKEREFER":     {Error, "%s can't be LIKE %s, which uses REFER (10.2.2.2)"},
	"AMBIGUOUS":     {Error, "the reference %s could mean %s or %s: qualify it further (10.2.3)"},
	"NOMEMBER":      {Error, "no structure member %s is declared"},
	"SUBLISTS":      {Error, "%s is followed by two lists of subscripts"},
	"STRUCTSCALAR":  {Error, "%s is a structure, and stands only as the target or value of an assignment or a PUT LIST item"},
	"STRUCTASSIGN":  {Error, "the structure %s can be assigned only to a structure identical to it: the same members, at the same levels, of the same types (10.2.3)"},
	"UNCONNECTED":   {Error, "%s is an unconnected array, a member of an array of structures, and can't be assigned as a whole (10.2.4.2)"},

	// Storage (sema's storage.go, PHASE-121's A.8; the User's Guide's
	// chapter 15). NOTWRITABLE, VALUEFORM, and GLOBALTWICE are govax's
	// readings where the manuals give the rule but no message.
	"NOTWRITABLE": {Error, "%s is %s, and can't be assigned a value"},
	"VALUEFORM":   {Error, "%s is VALUE, the value of a global symbol, so it must be a FIXED BINARY scalar, not %s (15.2.2)"},
	"VALUEINIT":   {Error, "%s is GLOBALDEF VALUE, so its INITIAL list must give it one constant value (15.2.2)"},
	"GLOBALTWICE": {Error, "%s is defined GLOBALDEF at line %d already, and only one declaration may define it (15.1.1)"},

	// The constants' messages. NOBINCONST is a form another PL/I has:
	// "There is no representation in VAX-11 PL/I for a fixed-point binary
	// constant" (8.2.1). CONSTRANGE and CONSTOVERFLOW are FIXEDOVERFLOW
	// found by the compiler, in a value it converts or folds.
	"NOBINCONST":    {Error, "%s is no VAX-11 PL/I constant: write a fixed-point binary value in decimal"},
	"CONSTBIG":      {Error, "the constant %s has more than %d digits"},
	"STRINGLONG":    {Error, "this string constant is longer than %d %s"},
	"CONSTRANGE":    {Error, "the value %s doesn't fit in the storage of %s"},
	"CONSTOVERFLOW": {Error, "the value of this constant expression, %s, is too large for %s"},

	// Arithmetic's (Phase 123's A.12). FLOATPREC is the User's Guide's
	// FLTBPREC and FLTDPREC in one; MIXEDSCALE is 8.2.2.3's rule, which
	// the manual gives without a message; CONSTUNDERFLOW and CONSTZERODIV
	// are UNDERFLOW and ZERODIVIDE found by the compiler (the User's
	// Guide's CONSTCOND is VAX-11 PL/I's one message for them all).
	"FLOATPREC":      {Warning, "%s is FLOAT of precision %d, which needs H_floating, and that only under /G_FLOAT: precision %d is used (Table 8-3)"},
	"FLOATDIGITS":    {Error, "the floating-point constant %s has more than %d digits in its mantissa"},
	"FLOATEXP":       {Error, "the floating-point constant %s needs an exponent of one to five digits (8.2.3.1)"},
	"CONSTUNDERFLOW": {Warning, "%s is too small for %s, and is zero"},
	"CONSTZERODIV":   {Error, "this constant expression divides by zero"},
	"NOTINT":         {Warning, "%s isn't an integer, and is converted to one here, its fraction dropped"},
	"MIXEDSCALE":     {Error, "%s combines a scaled FIXED DECIMAL value with a FIXED BINARY one, which VAX-11 PL/I doesn't allow: convert the binary value with DECIMAL() first (8.2.2.3)"},

	// The arithmetic built-ins' (Phase 123's A.9 and A.12). CONPREC is the
	// User's Guide's: a precision or scale must be known when compiling.
	"CONPREC":     {Error, "the %[2]s argument of %[1]s must be an integer constant"},
	"BUILTINARGS": {Error, "%s takes %s"},
	"BUILTINTYPE": {Error, "%s takes %s, not %s"},
	"BOUNDARRAY":  {Error, "the first argument of %s must be a whole array (19.2)"},
	"BOUNDDIM":    {Error, "the second argument of %s must be an integer constant from 1 to %d, the dimensions of the array"},

	// Strings' (Phase 124's A.13). BADCONCAT is 12.2.2's rule, which the
	// manual gives without a message; STRLONG a string expression whose
	// length, known when compiling, passes 32767 characters (8.3);
	// SUBSTRRANGE and SUBSTRLENGTH a SUBSTR whose constant position or
	// length lies outside its string (19.2's conditions on them).
	"BADCONCAT":    {Error, "|| joins two character strings or two bit strings, not %s and %s (12.2.2)"},
	"STRLONG":      {Error, "this string would be %d %s long, more than %d"},
	"SUBSTRRANGE":  {Error, "a SUBSTR of a string of %d %s can't start at %d (19.2)"},
	"SUBSTRLENGTH": {Error, "a SUBSTR can't take %d %s of a string of %d%s (19.2)"},

	// Bit strings' (Phase 124's A.13): NOTBIT a value that isn't a bit
	// string where one is needed, a test's or a logical operator's, which
	// is converted ("If any bit of the value is 1, then the test
	// expression is true", 14.4).
	"NOTBIT": {Warning, "this %s value is converted to a bit string %s"},

	// Conversions between arithmetic, character, and bit values (Phase
	// 124's A.5 and A.13). ASSIGNCVT, INITCVT, and NOTARITH are the User's
	// Guide's names for 12.4.3's "the compiler issues a warning message
	// that an implicit conversion is taking place"; BADCOMPARE is its error
	// for a comparison of a number with a string, which 12.2.2 forbids;
	// CONSTCONV a constant that can't be converted, compiled to fail when
	// the program runs, as Phase 123's constant conditions are.
	"ASSIGNCVT": {Warning, "this %s value is converted to %s by the assignment"},
	"INITCVT":   {Warning, "this INITIAL value, %s, is converted to %s"},
	"NOTARITH":  {Warning, "this %s value is converted to %s %s"},
	// COMPLEXUSE is a complex value (IBM's COMPLEX, a govax extension:
	// docs/planning/PHASE-136 - PLI COMPLEX.md, A.11's decision 8) where
	// only a real one may stand.
	"COMPLEXUSE": {Error, "a complex value isn't allowed %s"},
	"FORMATCPLX": {Error, "the items of a C format item must be F, E, or P items without an iteration factor, not %s"},

	"BADCOMPARE": {Error, "a %s value can't be compared with a %s one - convert one with a conversion built-in (12.2.2)"},
	"BADPICTURE": {Error, "the picture '%s' breaks a rule of 8.2.4.4: %s"},
	"DUPSIGN":    {Error, "the picture '%s' has more than one sign: %s"},
	"BADUNSPREF": {Error, "%s takes a scalar variable or an element, not a constant, an expression, or a structure"},
	"STRINGBIF":  {Error, "%s takes a variable whose parts are all fixed character strings and pictures, or all unaligned bit strings, and are connected"},
	"BADCONARG":  {Error, "%s converts a computational value, not a %s one"},
	"CONSTCONV":  {Warning, "the constant %s can't be converted to %s, so the conversion will fail when the program runs"},

	// A noncomputational value (a pointer, an offset, a label, an entry, a
	// file, an area) converted or compared otherwise than with its own
	// kind, govax's messages for what 12.2.2 and 12.4 leave out.
	"NOCONVERT": {Error, "a %s value can't be converted to %s: only computational values are converted (12.4)"},
	"NOCOMPARE": {Error, "a %s value can't be compared with a %s one (12.2.2)"},

	// Control flow's (Phase 125's A.13). BADLEAVE is a LEAVE that isn't
	// in a DO group of its own block, or names a label that isn't on one
	// around it (14.7).
	"BADLEAVE": {Error, "this LEAVE %s (14.7)"},

	// ITERATE, IBM's, a govax extension.
	"BADITERATE": {Error, "this ITERATE %s"},

	// IBM's programmer-named conditions, a govax extension.
	"CONDNAMEARG":  {Error, "a programmer-named condition is written CONDITION(name)"},
	"NOTCONDITION": {Error, "%s is %s, not a condition"},

	// IBM's array expressions, a govax extension.
	"ARRAYSHAPE":  {Error, "%s has %d dimensions here, and the first array of the array expression %d"},
	"ARRAYBOUNDS": {Error, "the bounds of %s in dimension %d aren't those of the first array of the array expression"},
	"CROSSSECT":   {Error, "a cross section of %s, with * as a subscript, may stand only in an array expression"},
	"NOTARRAYARG": {Error, "%s takes an array expression"},

	// IBM's SELECT (expression), a govax extension.
	"SELECTSUBJ": {Error, "the expression of a SELECT statement must be computational, not %s"},

	// IBM's compound assignment, a govax extension.
	"COMPOUNDTARGETS": {Error, "a compound assignment, %s, takes one target"},
	"ARGCOUNT":        {Error, "%s takes %d arguments, not %d (13.1.8.2)"},
	"EMPTYARG":        {Error, "%s takes no arguments"},

	// B.2.3: an argument left out between commas.
	"OMITTEDARG": {Error, "argument %d of %s is left out, which only an entry declared OPTIONS(VARIABLE) allows (B.2.3)"},
	"OMITTED":    {Error, "nothing is written here: an argument may be left out only in a call of an entry declared OPTIONS(VARIABLE) (B.2.3)"},
	"TOPOLOGY":   {Error, "argument %d of %s must be an array or structure of the shape of its parameter (13.1.8.2)"},
	"DUMMYARG":   {Warning, "argument %d of %s is a dummy argument: a %s variable where a %s parameter is (13.1.8.2)"},

	// Functions and their values (13.1.5–13.1.7), the User's Guide's names.
	"NOTSUBROUT": {Error, "%s is a function, with RETURNS, and is invoked by a function reference, not CALL (13.1.4)"},
	"SUBROUT":    {Error, "%s is a subroutine, without RETURNS, and is invoked by CALL, not as a function (13.1.5)"},
	"NORETVAL":   {Error, "a RETURN statement in a function must return a value (13.1.6)"},
	"RETVAL":     {Error, "a RETURN statement in a subroutine can't return a value (13.1.6)"},
	"RETVALCVT":  {Warning, "this %s value is converted to the function's type, %s, by the RETURN"},
	"BADRETVAL":  {Error, "a %s value can't be converted to the function's type, %s"},
	"RETANY":     {Error, "a returns descriptor can't be ANY"},
	"RETLENGTH":  {Error, "a returns descriptor can't be an array, a structure, or an area"},
	"RETSTAR":    {Error, "a * extent in a returns descriptor is allowed only as RETURNS(CHARACTER(*))"},

	// A main procedure's value is its image's status, govax's message.
	"MAINRETURNS": {Error, "the value of a main procedure is the exit status of its image, in R0, so it can't return %s, which goes back another way (13.1.6)"},

	// Pointers and based variables (9.5). LOCNEED, NOLOCNEED, and
	// NOTLOCATOR are the User's Guide's; ADDRARG is govax's.
	"LOCNEED":     {Error, "%s is a based variable referenced without a locator qualifier, and its declaration names none (9.5.5)"},
	"NOLOCNEED":   {Error, "%s isn't a based variable, so it can't be referenced with a locator qualifier (9.5.5)"},
	"NOTLOCATOR":  {Error, "%s isn't a pointer or offset value, which a locator qualifier must be (9.5.5)"},
	"NOTBASED":    {Error, "%s isn't the name of a BASED variable, which ALLOCATE and FREE take (9.5.3)"},
	"CTLSET":      {Error, "an ALLOCATE of %s, a CONTROLLED variable, can't have SET: its generations are its own (9.5.3)"},
	"NOTCTL":      {Error, "the ALLOCATION built-in takes the name of a CONTROLLED variable, not %s (19.2)"},
	"ALLOCSET":    {Error, "an ALLOCATE of %s needs SET(pointer): its declaration names no pointer variable to set (9.5.3)"},
	"OFFSETAREA":  {Error, "%s can't be converted between POINTER and OFFSET: there is no area to go by (9.5.1.2)"},
	"AREAUSE":     {Error, "an AREA is in no expression: it is only assigned, and only from an area of its extent (9.5.1.2)"},
	"AREADESC":    {Error, "%s is an area of %d bytes, more than the descriptor of an AREA(*) parameter can describe: its DSC$W_LENGTH, the extent, is at most 65,535"},
	"AREAASSIGN":  {Error, "this %s value can't be given to %s: an area is given only an area of its extent, and is in no other expression (9.5.1.2)"},
	"DEFBASE":     {Error, "%s can't be defined on that: the base of a DEFINED variable is a variable with storage of its own, not a based, defined, controlled, or VALUE one (9.7)"},
	"DEFPOSITION": {Error, "%s has POSITION, which needs it and its base both suitable for the same string overlay defining, and a position of at least 1 (9.7)"},
	"DEFMATCH":    {Warning, "%s matches its base by none of the rules of 9.7, and is taken as another view of the storage of its base, as VAX-11 PL/I takes a based reference (9.5.7.3)"},
	"DEFSIZE":     {Error, "%s reaches %d bytes into its base, which has %d (9.7)"},
	"REFERUSE":    {Error, "the REFER of %s needs a member of a BASED structure, its object a FIXED BINARY scalar member before it (10.2.2.2)"},
	"ADDRARG":     {Error, "%s takes a variable that starts on a byte: not a constant, an expression, a VALUE variable, an unconnected array, or a bit string inside a byte (9.5)"},

	// Calls to non-PL/I procedures (13.2.2). BADANYARG is the User's
	// Guide's; the others are govax's.
	"BADANYARG":   {Error, "%s can't be passed to an ANY or ANY VALUE parameter (13.2.2)"},
	"VALUEDESC":   {Error, "a %s parameter can't be passed by VALUE: only FIXED BINARY(31), BIT(32) ALIGNED, ENTRY, POINTER, and OFFSET fit in a longword (13.2.2.1)"},
	"OPTVARIABLE": {Error, "%s has OPTIONS(VARIABLE) but no parameter descriptor to pass its extra arguments by (13.2.1.1)"},
	"DESCUSE":     {Error, "the DESCRIPTOR built-in can stand only as an argument for an ANY parameter (13.2.2.3)"},
	"ESTABLISH":   {Warning, "%s here replaces the condition handler of a block with ON-units, or of the main procedure (the default handling of PL/I): establish a handler in a begin block or a procedure of its own"},
	"NOLINK":      {Error, "%s uses variables or procedures of the blocks around it, so its static link, which a routine given only its address can't supply: pass an external procedure, or one that uses nothing outside itself"},

	"NOLABEL":    {Error, "no statement is labeled %s (14.6.1)"},
	"NOTLABEL":   {Error, "a GOTO needs a label, not a %s value (14.6)"},
	"LABELUSE":   {Error, "a LABEL value can be given only to a LABEL variable, and a LABEL variable only a LABEL value"},
	"POINTERUSE": {Error, "a POINTER value can be given only to a POINTER variable, and a POINTER variable only a POINTER value, and its only comparisons are = and ^="},
	"FILEUSE":    {Error, "a FILE value can be given only to a FILE variable, and a FILE variable only a FILE value, and its only comparisons are = and ^= (16.1.1)"},
	"ENTRYUSE":   {Error, "an ENTRY value can be given only to an ENTRY variable, and an ENTRY variable only an ENTRY value, and its only comparisons are = and ^="},

	// SUMMARY closes a compilation that reported anything (List.Summary).
	// Its text starts with a capital, as the 1983 manual shows it; it is
	// the one message that does.
	"SUMMARY": {Informational, "Completed with %d error(s), %d warning(s), %d informational message(s)"},
}

// Known reports whether ident is a message in the table, and its
// severity.
func Known(ident string) (Severity, bool) {
	k, ok := messages[ident]

	return k.Severity, ok
}
