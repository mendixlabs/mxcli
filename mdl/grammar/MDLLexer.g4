/**
 * MDL (Mendix Definition Language) Lexer Grammar
 *
 * ANTLR4 lexer for parsing MDL syntax used by the Mendix REPL.
 * Converted from Chevrotain-based parser.
 *
 * Token ordering is critical - longer/more specific tokens must come before shorter ones.
 */
lexer grammar MDLLexer;

// Hand-written lexer helpers. In the Go target `@members` is package-level
// code, so these are methods on the generated lexer; the predicates below call
// them through the receiver `p` the generator names.
@lexer::members {
// StrictEscapeStream is the character stream of a script written in mdl 1 or
// later, where `''` is the only escape in a string literal and a backslash is
// an ordinary character (ADR-0010 R11). The escape rule changes where a
// literal ENDS — `'C:\'` is complete under mdl 1 and unterminated under mdl
// 0 — so it has to be decided before lexing, from the `mdl <n>;` header, and
// travel with the stream: every token keeps its stream, which is how the
// visitor reads a literal's value under the same rule it was lexed with.
type StrictEscapeStream struct{ antlr.CharStream }

// HasStrictEscapes reports whether in is lexed under mdl 1's string rules.
func HasStrictEscapes(in antlr.CharStream) bool {
	_, ok := in.(*StrictEscapeStream)
	return ok
}

// followsMemberSeparator reports whether the token just matched comes straight
// after a `/` or `.` member separator on the same line (spaces and tabs between
// them skipped), as `Error` does in `Obj/Error`. A block comment's closing `*/`
// is not a separator, and neither is a line break: a line comment ending in a
// full stop (`-- see the docs.`) must not swallow the `error message` clause on
// the next line.
//
// It is a right-edge predicate, so it runs only once the input has matched the
// rule; at the left edge ANTLR evaluates it at the start of every token, which
// disables the lexer's DFA cache and doubled `check` time on the examples. The
// token's start is therefore read from TokenStartCharIndex: LA(j) for a
// negative j is the character at Index()+j.
func (l *MDLLexer) followsMemberSeparator() bool {
	in := l.GetInputStream()
	at := func(k int) int { return in.LA(k - in.Index()) }
	for k := l.TokenStartCharIndex - 1; k >= 0; k-- {
		switch at(k) {
		case ' ', '\t':
			continue
		case '.':
			return true
		case '/':
			return k == 0 || at(k-1) != '*'
		}
		return false
	}
	return false
}

// isTrailingComma reports whether the ',' just matched ends a bracketed list:
// the next significant character closes a (), {} or [] (whitespace and
// comments skipped), and the one before it neither opens a list nor is another
// comma, so `()` stays the only spelling of an empty list and `(a,,)` stays an
// error.
func (l *MDLLexer) isTrailingComma() bool {
	in := l.GetInputStream()
	// The predicate runs with the comma consumed: LA(1) is the character
	// after it and LA(-1) the comma itself.
	for i := 1; ; i++ {
		switch c := in.LA(i); c {
		case ' ', '\t', '\r', '\n', '\v', '\f':
		case '-':
			if in.LA(i+1) != '-' {
				return false
			}
			for i++; in.LA(i+1) != '\n' && in.LA(i+1) != antlr.TokenEOF; i++ {
			}
		case '/':
			if in.LA(i+1) != '*' {
				return false
			}
			for i += 2; !(in.LA(i) == '*' && in.LA(i+1) == '/'); i++ {
				if in.LA(i) == antlr.TokenEOF {
					return false
				}
			}
			i++
		case ')', '}', ']':
			for j := -2; ; j-- {
				switch in.LA(j) {
				case ' ', '\t', '\r', '\n', '\v', '\f':
					continue
				case '(', '{', '[', ',', antlr.TokenEOF, 0:
					return false
				}
				return true
			}
		default:
			return false
		}
	}
}
}

// =============================================================================
// WHITESPACE AND COMMENTS
// =============================================================================

WS: [ \t\r\n\u000B\u000C]+ -> skip;

DOC_COMMENT: '/**' .*? '*/';  // Not hidden - used for documentation
BLOCK_COMMENT: '/*' .*? '*/' -> skip;
LINE_COMMENT: '--' ~[\r\n]* -> skip;

// =============================================================================
// MULTI-WORD KEYWORDS (must come before single-word variants)
// =============================================================================

// These use fragment rules to handle optional whitespace
IS_NOT_NULL: I S WS+ N O T WS+ N U L L;
IS_NULL: I S WS+ N U L L;
NOT_NULL: N O T WS+ N U L L;
GROUP_BY: G R O U P WS+ B Y;
ORDER_BY: O R D E R WS+ B Y;
SORT_BY: S O R T WS+ B Y;
// `search by Attr, Attr2` on a List View database source — the attributes its
// search bar filters on (Forms$ListViewSearch.SearchRefs). Shaped on SORT_BY
// deliberately: same position, same comma list, so one example teaches both.
SEARCH_BY: S E A R C H WS+ B Y;
NON_PERSISTENT: N O N '-' P E R S I S T E N T;
// `ReferenceSet`, the Mendix type name describe writes; `reference_set` is the
// old second spelling (R8, ako/mxcli#752).
REFERENCE_SET: R E F E R E N C E S E T
             | R E F E R E N C E '_' S E T /* @alias MDL-DEPR023 */;
LIST_OF: L I S T WS+ O F;

// Delete behavior compound keywords
DELETE_AND_REFERENCES: D E L E T E WS+ A N D WS+ R E F E R E N C E S
                     | D E L E T E '_' A N D '_' R E F E R E N C E S
                     | D E L E T E A N D R E F E R E N C E S;
DELETE_BUT_KEEP_REFERENCES: D E L E T E WS+ B U T WS+ K E E P WS+ R E F E R E N C E S
                          | D E L E T E '_' B U T '_' K E E P '_' R E F E R E N C E S
                          | D E L E T E B U T K E E P R E F E R E N C E S;
DELETE_IF_NO_REFERENCES: D E L E T E WS+ I F WS+ N O WS+ R E F E R E N C E S
                       | D E L E T E '_' I F '_' N O '_' R E F E R E N C E S
                       | D E L E T E I F N O R E F E R E N C E S;

// =============================================================================
// DDL KEYWORDS
// =============================================================================

CREATE: C R E A T E;
ALTER: A L T E R;
DROP: D R O P;
RENAME: R E N A M E;
MOVE: M O V E;
MODIFY: M O D I F Y;

// `merge <label>` declares a join point in a microflow body. It was an
// IDENTIFIER until it became a statement keyword, which is why it appears in
// both `annotationName` (for the older `@merge(x, y)` layout hint) and
// `keyword` (so an entity or variable called "merge" still parses).
MERGE: M E R G E;

// `describe microflow X normalized` selects Mode 3 rendering. Like MERGE it is
// a word people already use as a name, so it goes in `keyword` too and an
// entity or variable called "normalized" still parses.
NORMALIZED: N O R M A L I Z E D;

// `describe microflow X with handles` prints the content address of each
// activity (ADR-0012). In `keyword` too, so "handles" still parses as a name.
HANDLES: H A N D L E S;

// `command = $Cmd include associations (M.A (M.B))` — a call external action
// argument's Associations to include (ako/mxcli#1914). In `keyword` too, so
// "include" still parses as a name.
INCLUDE: I N C L U D E;

ENTITY: E N T I T Y;
PERSISTENT: P E R S I S T E N T;
VIEW: V I E W;
EXTERNAL: E X T E R N A L;
ASSOCIATION: A S S O C I A T I O N;
ENUMERATION: E N U M E R A T I O N;
MODULE: M O D U L E;
MICROFLOW: M I C R O F L O W;
NANOFLOW: N A N O F L O W;
WORKFLOW: W O R K F L O W;
PAGE: P A G E;
SNIPPET: S N I P P E T;
BUILDING: B U I L D I N G;
BLOCK: B L O C K;
LAYOUT: L A Y O U T;
CONSTANT: C O N S T A N T;

ATTRIBUTE: A T T R I B U T E;
COLUMN: C O L U M N;
COLUMNS: C O L U M N S;
INDEX: I N D E X;
OWNER: O W N E R;
STORE: S T O R E;
REFERENCE: R E F E R E N C E;
GENERALIZATION: G E N E R A L I Z A T I O N;
EXTENDS: E X T E N D S;

ADD: A D D;
SET: S E T;
POSITION: P O S I T I O N;
DOCUMENTATION: D O C U M E N T A T I O N;
STORAGE: S T O R A G E;
TABLE: T A B L E;

// Delete behavior keywords
DELETE_BEHAVIOR: D E L E T E '_'? B E H A V I O R;

// SQL referential actions. Mendix's three delete behaviours are exactly SQL's
// CASCADE / RESTRICT / SET NULL, and MDL's FROM/TO already matches a foreign
// key's direction — FROM owns the key, TO is referenced — so `ON DELETE
// RESTRICT` reads the way it does in `CREATE TABLE` with no Mendix-specific
// knowledge. Verified against a Studio Pro reference (ako/TestApp
// Mappings.Order_Customer): ParentPointer -> Order (FK owner, the FROM),
// ChildPointer -> Customer (referenced, the TO).
//
// ERROR_MESSAGE, not ERROR: `ERROR` is already a token, and the compound name
// mirrors Studio Pro's own label ("Error message if 'X' object cannot be
// deleted"). SQL's RESTRICT has no custom message, so this clause is a Mendix
// extension rather than something borrowed.
RESTRICT: R E S T R I C T;
//
// `error message` is the one spelling (R8, ako/mxcli#752); the other two are
// aliases, and so are `error`, `feedback` where a rule takes a message.
//
// Never right after a `/` or `.` member separator: there `Error` is a member's
// name, so `validation feedback $E/Error message 'x'` — what describe writes
// for an attribute called Error — is the attribute and then the MESSAGE
// keyword, not this clause (mendixlabs/mxcli#1720).
ERROR_MESSAGE: ( E R R O R WS+ M E S S A G E
             | E R R O R '_' M E S S A G E /* @alias MDL-DEPR021 */
             | E R R O R M E S S A G E /* @alias MDL-DEPR021 */
             ) {!p.followsMemberSeparator()}?;
CASCADE: C A S C A D E;
PREVENT: P R E V E N T;

// External entity capability flags
ALLOW_CREATE_CHANGE_LOCALLY: A L L O W '_'? C R E A T E '_'? C H A N G E '_'? L O C A L L Y;

// =============================================================================
// CONNECTION KEYWORDS
// =============================================================================

CONNECT: C O N N E C T;
DISCONNECT: D I S C O N N E C T;
LOCAL: L O C A L;
PROJECT: P R O J E C T;
RUNTIME: R U N T I M E;
BRANCH: B R A N C H;
TOKEN: T O K E N;
HOST: H O S T;
PORT: P O R T;
SHOW: S H O W;
LIST_KW: L I S T;
DESCRIBE: D E S C R I B E;
USE: U S E;
INTROSPECT: I N T R O S P E C T;
DEBUG: D E B U G;

// =============================================================================
// OQL / QUERY KEYWORDS
// =============================================================================

SELECT: S E L E C T;
FROM: F R O M;
WHERE: W H E R E;
HAVING: H A V I N G;
FIRST: F I R S T;
OFFSET: O F F S E T;
LIMIT: L I M I T;
AS: A S;
RETURNS: R E T U R N S;
RETURNING: R E T U R N I N G;

// CASE expression
CASE: C A S E;
WHEN: W H E N;
THEN: T H E N;
ELSE: E L S E;
END: E N D;

// DISTINCT/ALL
DISTINCT: D I S T I N C T;
ALL: A L L;

// JOIN keywords
JOIN: J O I N;
LEFT: L E F T;
RIGHT: R I G H T;
INNER: I N N E R;
OUTER: O U T E R;
FULL: F U L L;
CROSS: C R O S S;
ON: O N;

// Sort direction
ASC: A S C;
DESC: D E S C;

// =============================================================================
// ANCHOR ANNOTATION KEYWORDS
// =============================================================================

// Sides of an activity box a SequenceFlow can attach to, used by the
// @anchor(from: X, to: Y) annotation and its per-branch variants.
TOP: T O P;
BOTTOM: B O T T O M;
ANCHOR: A N C H O R;

// =============================================================================
// MICROFLOW KEYWORDS
// =============================================================================

BEGIN: B E G I N;
DECLARE: D E C L A R E;
CHANGE: C H A N G E;
RETRIEVE: R E T R I E V E;
DELETE: D E L E T E;
COMMIT: C O M M I T;
ROLLBACK: R O L L B A C K;

LOOP: L O O P;
WHILE: W H I L E;
IF: I F;
ELSIF: E L S I F;
ELSEIF: E L S E I F;
CONTINUE: C O N T I N U E;
BREAK: B R E A K;
RETURN: R E T U R N;
THROW: T H R O W;
LOG: L O G;
CALL: C A L L;
DOWNLOAD: D O W N L O A D;
SYNCHRONIZE: S Y N C H R O N I Z E;
UNSYNCHRONIZED: U N S Y N C H R O N I Z E D;
BROWSER: B R O W S E R;
WEB: W E B;
PROGRESSIVE: P R O G R E S S I V E;  // `progressive web app` on a navigation profile (Studio Pro's name)
RAW: R A W;
JAVA: J A V A;
JAVASCRIPT: J A V A S C R I P T;
ACTION: A C T I O N;
ACTIONS: A C T I O N S;
CLOSE: C L O S E;

NODE: N O D E;
EVENTS: E V E N T S;

// List operations
HEAD: H E A D;
TAIL: T A I L;
FIND: F I N D;
SORT: S O R T;
UNION: U N I O N;
INTERSECT: I N T E R S E C T;
SUBTRACT: S U B T R A C T;
CONTAINS: C O N T A I N S;
AVERAGE: A V E R A G E;
MINIMUM: M I N I M U M;
MAXIMUM: M A X I M U M;
// Mendix's three newer aggregate functions. ALL is already a token above.
REDUCE: R E D U C E;
ANY: A N Y;
INITIAL: I N I T I A L;
// reduce $L from <initial> as <type> using <expression> (#733).
USING: U S I N G;
LIST: L I S T;
REMOVE: R E M O V E;
EQUALS_OP: E Q U A L S;

// Log levels
INFO: I N F O;
WARNING: W A R N I N G;
TRACE: T R A C E;
CRITICAL: C R I T I C A L;
// `log ... with stacktrace` — the Log message activity's "Include latest stack trace".
STACKTRACE: S T A C K T R A C E;
WITH: W I T H;
EMPTY: E M P T Y;
OBJECT: O B J E C T;
OBJECTS: O B J E C T S;
// SHOW MESSAGE … BLOCKING — Studio Pro's "blocking" checkbox on a message
// action. Listed in the `keyword` rule too, so `blocking` stays usable as an
// ordinary identifier.
BLOCKING: B L O C K I N G;

// =============================================================================
// PAGE / WIDGET KEYWORDS
// =============================================================================

PAGES: P A G E S;
LAYOUTS: L A Y O U T S;
SNIPPETS: S N I P P E T S;
BLOCKS: B L O C K S;

PLACEHOLDER: P L A C E H O L D E R;
SCROLLCONTAINER: S C R O L L C O N T A I N E R;
SCROLLREGION: R E G I O N;
MENUBAR: M E N U B A R;
SIMPLEMENUBAR: S I M P L E M E N U B A R;
SIDEBARTOGGLE: S I D E B A R T O G G L E;
LAYOUTHEADER: L A Y O U T H E A D E R;
NAVIGATIONTREE: N A V I G A T I O N T R E E;
SNIPPETCALL: S N I P P E T C A L L;

// Grid/Layout widgets
LAYOUTGRID: L A Y O U T G R I D;
DATAGRID: D A T A G R I D;
DATAVIEW: D A T A V I E W;
LISTVIEW: L I S T V I E W;
GALLERY: G A L L E R Y;
CONTAINER: C O N T A I N E R;
ROW: R O W;
ITEM: I T E M;
CELL: C E L L;   // legacy table cell address: `table1 cell(row, column)`
WRAP: W R A P;   // alter page: `wrap <widget> in { <container> }` (ako/mxcli#2122)
CONTROLBAR: C O N T R O L B A R;
SEARCH: S E A R C H;
SEARCHBAR: S E A R C H B A R;
NAVIGATIONLIST: N A V I G A T I O N L I S T;

// Object-list container keywords for pluggable widgets (Phase 1 — issue #538).
// Each keyword corresponds to a singular form of a Type:"object"+IsList:true
// property in a widget's MPK XML (e.g. Accordion `groups` → GROUP).
GROUP: G R O U P;                       // Accordion groups
CUSTOMITEM: C U S T O M I T E M;        // PopupMenu customItems
MARKER: M A R K E R;                    // Maps markers
DYNAMICMARKER: D Y N A M I C M A R K E R; // Maps dynamicMarkers
SERIES: S E R I E S;                    // AreaChart / chart series
LINE: L I N E;                          // LineChart / TimeSeries / BubbleChart lines
SCALECOLOR: S C A L E C O L O R;        // HeatMap scaleColors
CUSTOMBUTTON: C U S T O M B U T T O N;  // FileUploader customButtons
ALLOWEDFILEFORMAT: A L L O W E D F I L E F O R M A T; // FileUploader allowedFileFormats

// Dual-stack keywords (Phase 2 — issue #539). LEGACY* keywords route to the
// dojo-based native widgets even on Mendix 11+ where the pluggable React
// equivalent has become the default for the generic keyword.
LEGACYDATAGRID: L E G A C Y D A T A G R I D;

// Button widgets
ACTIONBUTTON: A C T I O N B U T T O N;
LINKBUTTON: L I N K B U T T O N;
BUTTON: B U T T O N;

// Text/Display widgets
TITLE: T I T L E;
DYNAMICTEXT: D Y N A M I C T E X T;
DYNAMIC: D Y N A M I C;
STATICTEXT: S T A T I C T E X T;
LABEL: L A B E L;

// Input widgets
TEXTBOX: T E X T B O X;
TEXTAREA: T E X T A R E A;
DATEPICKER: D A T E P I C K E R;
RADIOBUTTONS: R A D I O B U T T O N S;
DROPDOWN: D R O P D O W N;
COMBOBOX: C O M B O B O X;
CHECKBOX: C H E C K B O X;
REFERENCESELECTOR: R E F E R E N C E S E L E C T O R;
INPUTREFERENCESETSELECTOR: I N P U T R E F E R E N C E S E T S E L E C T O R;
FILEINPUT: F I L E I N P U T;
FILEMANAGER: F I L E M A N A G E R;  // Forms$FileManager (mendixlabs/mxcli#151)
IMAGEINPUT: I M A G E I N P U T;

// Custom/Filter/Pluggable widgets
CUSTOMWIDGET: C U S T O M W I D G E T;
PLUGGABLEWIDGET: P L U G G A B L E W I D G E T;
TEXTFILTER: T E X T F I L T E R;
NUMBERFILTER: N U M B E R F I L T E R;
DROPDOWNFILTER: D R O P D O W N F I L T E R;
DATEFILTER: D A T E F I L T E R;
DROPDOWNSORT: D R O P D O W N S O R T;
FILTER: F I L T E R;

// Widget properties
WIDGET: W I D G E T;
WIDGETS: W I D G E T S;
CAPTION: C A P T I O N;
ICON: I C O N;
// DARK selects the dark-mode variant of a toolbox icon or image
// (EXPOSED AS … ICON DARK 'icon-dark.png').
DARK: D A R K;
TOOLTIP: T O O L T I P;
DATASOURCE: D A T A S O U R C E;
SOURCE_KW: S O U R C E;
SELECTION: S E L E C T I O N;
FOOTER: F O O T E R;
HEADER: H E A D E R;
CONTENT: C O N T E N T;
RENDERMODE: R E N D E R M O D E;

// V3 property keywords
BINDS: B I N D S;
ATTR: A T T R;
CONTENTPARAMS: C O N T E N T P A R A M S;
CAPTIONPARAMS: C A P T I O N P A R A M S;
PARAMS: P A R A M S;
VARIABLES_KW: V A R I A B L E S;
DESKTOPWIDTH: D E S K T O P W I D T H;
TABLETWIDTH: T A B L E T W I D T H;
PHONEWIDTH: P H O N E W I D T H;
CLASS: C L A S S;
STYLE: S T Y L E;
BUTTONSTYLE: B U T T O N S T Y L E;
DESIGN: D E S I G N;
PROPERTIES: P R O P E R T I E S;
DESIGNPROPERTIES: D E S I G N P R O P E R T I E S;
STYLING: S T Y L I N G;
CLEAR: C L E A R;
WIDTH: W I D T H;
HEIGHT: H E I G H T;
AUTOFILL: A U T O F I L L;
AUTOFIT: A U T O F I T;
URL: U R L;
FOLDER: F O L D E R;
FOLDERS: F O L D E R S;
PASSING: P A S S I N G;
CONTEXT: C O N T E X T;
EDITABLE: E D I T A B L E;
READONLY: R E A D O N L Y;
ATTRIBUTES: A T T R I B U T E S;
FILTERTYPE: F I L T E R T Y P E;
IMAGE: I M A G E;
// GLYPH names Mendix's legacy icon element (Forms$GlyphIcon), a numeric
// character code rather than a reference into a collection.
GLYPH: G L Y P H;
GLYPHS: G L Y P H S;
QUEUE: Q U E U E;
QUEUES: Q U E U E S;
SCHEDULED: S C H E D U L E D;
REGULAR: R E G U L A R;
EXPRESSIONS: E X P R E S S I O N S;
COLLECTION: C O L L E C T I O N S?;   // accept singular + plural ("collection(s)")
JAR: J A R;
DEPENDENCY: D E P E N D E N C Y;
DEPENDENCIES: D E P E N D E N C I E S;
EXCLUSION: E X C L U S I O N;
ARTIFACT: A R T I F A C T;
INCLUDED: I N C L U D E D;
MODEL: M O D E L;
ML: M L; // `call ml model` (ako/mxcli#2623); a name too, see the keyword rule
MODELS: M O D E L S;
AGENT: A G E N T;
AGENTS: A G E N T S;
TOOL: T O O L;
KNOWLEDGE: K N O W L E D G E;
BASES: B A S E S;
CONSUMED: C O N S U M E D;
// CONSUME must stay distinct from CONSUMED above: ANTLR's longest match keeps
// `consumed` on CONSUMED whichever order they appear in, so this only adds the
// shorter word. Body item of a consumed business event service (#2384 §5.1).
CONSUME: C O N S U M E;
MCP: M C P;
STATICIMAGE: S T A T I C I M A G E;
DYNAMICIMAGE: D Y N A M I C I M A G E;
CUSTOMCONTAINER: C U S T O M C O N T A I N E R;
TABCONTAINER: T A B C O N T A I N E R;
TABPAGE: T A B P A G E;
GROUPBOX: G R O U P B O X;
VISIBLE: V I S I B L E;
SAVECHANGES: S A V E C H A N G E S;
// Page actions are the words a microflow uses (R8, ako/mxcli#752). The
// two-word actions whose words are not tokens of their own are one token that
// admits both spellings; the snake-case one is the deprecated alias, told
// apart by its underscore. The rest (show page, close page, create object,
// open link, call microflow) are token sequences in actionExprV3.
SAVE_CHANGES: S A V E WS+ C H A N G E S
            | S A V E '_' C H A N G E S /* @alias MDL-DEPR020 */;
CANCEL_CHANGES: C A N C E L WS+ C H A N G E S
              | C A N C E L '_' C H A N G E S /* @alias MDL-DEPR020 */;
CLOSE_PAGE: C L O S E '_' P A G E;
SHOW_PAGE: S H O W '_' P A G E;
DELETE_ACTION: D E L E T E '_' A C T I O N;
DELETE_OBJECT: D E L E T E '_' O B J E C T;
CREATE_OBJECT: C R E A T E '_' O B J E C T;
CALL_MICROFLOW: C A L L '_' M I C R O F L O W;
CALL_NANOFLOW: C A L L '_' N A N O F L O W;
OPEN_LINK: O P E N '_' L I N K;
SIGN_OUT: S I G N WS+ O U T
        | S I G N '_' O U T /* @alias MDL-DEPR020 */;
CANCEL: C A N C E L;

// Button styles
PRIMARY: P R I M A R Y;
// DEFAULT is defined below (used for both button style and attribute default values)
SUCCESS: S U C C E S S;
DANGER: D A N G E R;
WARNING_STYLE: W A R N I N G;
INFO_STYLE: I N F O;
TEMPLATE: T E M P L A T E;
TEMPLATES: T E M P L A T E S;
ONCLICK: O N C L I C K;
ONCHANGE: O N C H A N G E;
TABINDEX: T A B I N D E X;

// Render modes / heading levels
H1: H '1';
H2: H '2';
H3: H '3';
H4: H '4';
H5: H '5';
H6: H '6';
PARAGRAPH: P A R A G R A P H;

// =============================================================================
// DATA TYPE KEYWORDS
// =============================================================================

STRING_TYPE: S T R I N G;
INTEGER_TYPE: I N T E G E R;
LONG_TYPE: L O N G;
DECIMAL_TYPE: D E C I M A L;
BOOLEAN_TYPE: B O O L E A N;
DATETIME_TYPE: D A T E T I M E;
DATE_TYPE: D A T E;
AUTONUMBER_TYPE: A U T O N U M B E R;
AUTOOWNER_TYPE: A U T O O W N E R;
AUTOCHANGEDBY_TYPE: A U T O C H A N G E D B Y;
AUTOCREATEDDATE_TYPE: A U T O C R E A T E D D A T E;
AUTOCHANGEDDATE_TYPE: A U T O C H A N G E D D A T E;
BINARY_TYPE: B I N A R Y;
HASHEDSTRING_TYPE: H A S H E D S T R I N G;
CURRENCY_TYPE: C U R R E N C Y;
FLOAT_TYPE: F L O A T;
STRINGTEMPLATE_TYPE: S T R I N G T E M P L A T E;
ENUM_TYPE: E N U M;

// =============================================================================
// AGGREGATE FUNCTIONS
// =============================================================================

COUNT: C O U N T;
SUM: S U M;
AVG: A V G;
MIN: M I N;
MAX: M A X;
LENGTH: L E N G T H;
TRIM: T R I M;
COALESCE: C O A L E S C E;
CAST: C A S T;

// =============================================================================
// LOGICAL / COMPARISON KEYWORDS
// =============================================================================

AND: A N D;
OR: O R;
NOT: N O T;
NULL: N U L L;
IN: I N;
BETWEEN: B E T W E E N;
LIKE: L I K E;
MATCH: M A T C H;
EXISTS: E X I S T S;
UNIQUE: U N I Q U E;
DEFAULT: D E F A U L T;
TRUE: T R U E;
FALSE: F A L S E;

// =============================================================================
// VALIDATION / CONSTRAINT KEYWORDS
// =============================================================================

VALIDATION: V A L I D A T I O N;
FEEDBACK: F E E D B A C K;
RULE: R U L E;
REQUIRED: R E Q U I R E D;
NULLABLE: N U L L A B L E;                 // MODIFY ATTRIBUTE … NULLABLE — clears NOT NULL (Bug 12a)
OPTIONAL: O P T I O N A L;                 // Params: ( $P: Type OPTIONAL ) — an 11.5+ page parameter that is not required (mendixlabs/mxcli#1640)
LOCALIZED: L O C A L I Z E D;              // DateTime [NOT] LOCALIZED — DateTimeAttributeType.LocalizeDate (#1373)
ERROR: E R R O R;
IGNORE: I G N O R E;
OVERRIDABLE: O V E R R I D A B L E;
RAISE: R A I S E;
RANGE: R A N G E;
REGEX: R E G E X;
PATTERN: P A T T E R N;
EXPRESSION: E X P R E S S I O N;
XPATH: X P A T H;
CONSTRAINT: C O N S T R A I N T;
CALCULATED: C A L C U L A T E D;

// =============================================================================
// REST CLIENT KEYWORDS
// =============================================================================

REST: R E S T;
SERVICE: S E R V I C E;
SERVICES: S E R V I C E S;
ODATA: O D A T A;
OPENAPI: O P E N A P I;
BASE: B A S E;
AUTH: A U T H;
AUTHENTICATION: A U T H E N T I C A T I O N;
AUTHENTICATIONS: A U T H E N T I C A T I O N S;  // LIST AUTHENTICATIONS (Mendix 11.18 authentication documents)
CREDENTIALS: C R E D E N T I A L S;  // CREATE AUTHENTICATION … OAUTH CLIENT CREDENTIALS ( … )
BASIC: B A S I C;
NOTHING: N O T H I N G;
OAUTH: O A U T H;
OPERATION: O P E R A T I O N;
METHOD: M E T H O D;
PATH: P A T H;
TIMEOUT: T I M E O U T;
BODY: B O D Y;
RESPONSE: R E S P O N S E;
REQUEST: R E Q U E S T;
SEND: S E N D;
// Send Email activity (Microflows$SendEmailAction, 11.13+). Its settings are
// property-list keys (identifiers), so the verb is the only new word.
EMAIL: E M A I L;
// Metrics activities (Microflows$*MeterAction): `increment counter …`, `set gauge …`.
INCREMENT: I N C R E M E N T;
COUNTER: C O U N T E R;
GAUGE: G A U G E;
// Integrated testing (Mendix 11.18): the Assert activity and the Testflow document.
ASSERT: A S S E R T;
TESTFLOW: T E S T F L O W;
TESTFLOWS: T E S T F L O W S;
RECEIVE: R E C E I V E;
DEPRECATED: D E P R E C A T E D;
RESOURCE: R E S O U R C E;
JSON: J S O N;
XML: X M L;
STATUS: S T A T U S;
FILE_KW: F I L E;
VERSION: V E R S I O N;
GET: G E T;
POST: P O S T;
PUT: P U T;
PATCH: P A T C H;
API: A P I;

// Microflow document properties (mendixlabs/mxcli#1120 follow-up). All five are
// in identifierOrKeyword so they stay usable as element names — HIDDEN and
// ALLOW in particular are plausible attribute names.
HIDDEN_KW: H I D D E N;  // HIDDEN is reserved by ANTLR (the hidden channel)
ALLOW: A L L O W;
DISALLOW: D I S A L L O W;
CONCURRENT: C O N C U R R E N T;
EXECUTION: E X E C U T I O N;
CLIENT: C L I E N T;
CLIENTS: C L I E N T S;
PUBLISH: P U B L I S H;
PUBLISHED: P U B L I S H E D;
EXPOSE: E X P O S E;
CONTRACT: C O N T R A C T;
NAMESPACE_KW: N A M E S P A C E;
SESSION: S E S S I O N;
GUEST: G U E S T;
PAGING: P A G I N G;
NOT_SUPPORTED: N O T '_' S U P P O R T E D;
USERNAME: U S E R N A M E;
PASSWORD: P A S S W O R D;
CONNECTION: C O N N E C T I O N;
DATABASE: D A T A B A S E;
QUERY: Q U E R Y;
MAP: M A P;
MAPPING: M A P P I N G;
MAPPINGS: M A P P I N G S;
IMPORT: I M P O R T;
VIA: V I A;
KEY: K E Y;
INTO: I N T O;
BATCH: B A T C H;
LINK: L I N K;
EXPORT: E X P O R T;
GENERATE: G E N E R A T E;
CONNECTOR: C O N N E C T O R;
EXEC: E X E C;
TABLES: T A B L E S;
VIEWS: V I E W S;
EXPOSED: E X P O S E D;
// `extra code $$ … $$`: a Java action's EXTRA CODE section (ako/mxcli#1702).
// Both stay names (keyword rule): `Code` is a common attribute.
EXTRA: E X T R A;
CODE: C O D E;
PLATFORM: P L A T F O R M;
PARAMETER: P A R A M E T E R;
PARAMETERS: P A R A M E T E R S;
HEADERS: H E A D E R S;

// Navigation keywords
NAVIGATION: N A V I G A T I O N;
// Offline synchronization. SYNC is safe beside SYNCHRONIZE (declared earlier,
// for the nanoflow activity): ANTLR takes the longest match, so "synchronize"
// is never lexed as SYNC followed by an identifier.
SYNC: S Y N C;
ONLINE: O N L I N E;
NEVER: N E V E R;
PRESERVE: P R E S E R V E;
MENU_KW: M E N U;
HOMES: H O M E S;
HOME: H O M E;
LOGIN: L O G I N;
FOUND: F O U N D;

// =============================================================================
// UTILITY KEYWORDS
// =============================================================================

MODULES: M O D U L E S;
ENTITIES: E N T I T I E S;
ASSOCIATIONS: A S S O C I A T I O N S;
MICROFLOWS: M I C R O F L O W S;
NANOFLOWS: N A N O F L O W S;
WORKFLOWS: W O R K F L O W S;
ENUMERATIONS: E N U M E R A T I O N S;
CONSTANTS: C O N S T A N T S;
CONNECTIONS: C O N N E C T I O N S;

// Fragment keywords
DEFINE: D E F I N E;
FRAGMENT: F R A G M E N T;
FRAGMENTS: F R A G M E N T S;
SLOT: S L O T;
LANGUAGES: L A N G U A G E S;
TRANSLATIONS: T R A N S L A T I O N S;   // create/describe translations for <lang>
MARKETPLACE: M A R K E T P L A C E;      // translations without marketplace (ako/mxcli#970)

// ALTER PAGE keywords
INSERT: I N S E R T;
BEFORE: B E F O R E;
AFTER: A F T E R;

UPDATE: U P D A T E;
REFRESH: R E F R E S H;
CHECK: C H E C K;
BUILD: B U I L D;
EXECUTE: E X E C U T E;
SCRIPT: S C R I P T;
LINT: L I N T;
RULES: R U L E S;
TEXT: T E X T;
SARIF: S A R I F;
DEFINITION: D E F I N I T I O N;
DEFINITIONS: D E F I N I T I O N S;   // `list message definitions` (11.15 documents, ako/mxcli#987)
ROOT: R O O T;
MESSAGE: M E S S A G E;
MESSAGES: M E S S A G E S;
CHANNELS: C H A N N E L S;
COMMENT: C O M M E N T;
CUSTOM_NAME_MAP: C U S T O M WS+ N A M E WS+ M A P;
CATALOG: C A T A L O G;
FORCE: F O R C E;
BACKGROUND: B A C K G R O U N D;
COMMUNITY: C O M M U N I T Y;
COMMUNITIES: C O M M U N I T I E S;
RESOLUTION: R E S O L U T I O N;
CALLERS: C A L L E R S;
CALLEES: C A L L E E S;
REFERENCES: R E F E R E N C E S;
TRANSITIVE: T R A N S I T I V E;
IMPACT: I M P A C T;
DEPTH: D E P T H;
STRUCTURE: S T R U C T U R E;
STRUCTURES: S T R U C T U R E S;
SCHEMA: S C H E M A;
SCHEMAS: S C H E M A S;
TYPE: T Y P E;
VALUE: V A L U E;
VALUES: V A L U E S;
SINGLE: S I N G L E;
MULTIPLE: M U L T I P L E;
NONE: N O N E;
BOTH: B O T H;
TO: T O;
OF: O F;
OVER: O V E R;
FOR: F O R;
REPLACE: R E P L A C E;
EXAMPLE: E X A M P L E;   // `example '...'` on a message definition member
MEMBER: M E M B E R;      // `add member X` — ANTLR prefers the longest match,
MEMBERS: M E M B E R S;   // so "members" still lexes as MEMBERS
ATTRIBUTE_NAME: A T T R I B U T E N A M E;
FORMAT: F O R M A T;
SQL: S Q L;
WITHOUT: W I T H O U T;
DRY: D R Y;
RUN: R U N;
WIDGETTYPE: W I D G E T T Y P E;

// =============================================================================
// BUSINESS EVENTS / SETTINGS KEYWORDS
// =============================================================================

BUSINESS: B U S I N E S S;
EVENT: E V E N T;
HANDLER: H A N D L E R;
SUBSCRIBE: S U B S C R I B E;
SETTINGS: S E T T I N G S;
CONFIGURATION: C O N F I G U R A T I O N;
CUSTOM: C U S T O M; // `alter settings custom 'Name' value …` (ako/mxcli#2947); a name too, see the keyword rule

// =============================================================================
// VERSION FEATURE REGISTRY KEYWORDS
// =============================================================================

FEATURES: F E A T U R E S;
ADDED: A D D E D;
SINCE: S I N C E;

// =============================================================================
// SECURITY KEYWORDS
// =============================================================================

SECURITY: S E C U R I T Y;
ROLE: R O L E;
ROLES: R O L E S;
GRANT: G R A N T;
REVOKE: R E V O K E;
PRODUCTION: P R O D U C T I O N;
PROTOTYPE: P R O T O T Y P E;
MANAGE: M A N A G E;
DEMO: D E M O;
MATRIX: M A T R I X;
APP: A P P;  // `alter app security` (R10: Studio Pro's name for project security)
AI: A I;     // `ai model` (R10: Studio Pro's name for the agent editor's model document)
SAMPLE: S A M P L E;  // `create json structure … sample '…'` (R10)
APPLY: A P P L Y;
ACCESS: A C C E S S;
LEVEL: L E V E L;
STRICT: S T R I C T;
MODE: M O D E;
USER: U S E R;
TASK: T A S K;
DECISION: D E C I S I O N;
SPLIT: S P L I T;
OUTCOME: O U T C O M E;
OUTCOMES: O U T C O M E S;
TARGETING: T A R G E T I N G;
TARGET: T A R G E T;
NOTIFICATION: N O T I F I C A T I O N;
TIMER: T I M E R;
JUMP: J U M P;
OPTION: O P T I O N;   // `apply jump to option $Details` (ako/mxcli#2703); a name too, see the keyword rule
OPTIONS: O P T I O N S; // `generate jump to options $Workflow` (ako/mxcli#2703); a name too
DUE: D U E;
OVERVIEW: O V E R V I E W;
DATE: D A T E;
CHANGED: C H A N G E D;
CREATED: C R E A T E D;
PARALLEL: P A R A L L E L;
WAIT: W A I T;
ANNOTATION: A N N O T A T I O N;
ANNOTATIONS: A N N O T A T I O N S;
// AT_KW is the WORD "at" — DROP ANNOTATION AT (x, y). The AT token is the '@'
// symbol that opens an annotation like @position, so it cannot serve here.
AT_KW: A T;
BOUNDARY: B O U N D A R Y;
INTERRUPTING: I N T E R R U P T I N G;
NON: N O N;
SUBPROCESS: S U B P R O C E S S;
// `adhoc subprocess … completes when …` (Mendix 11.18 ad-hoc sub-process) and
// the microflow action `activate adhoc activity` (ako/mxcli#3229). All three
// stay names: they are in the `keyword` rule.
ADHOC: A D H O C;
COMPLETES: C O M P L E T E S;
ACTIVATE: A C T I V A T E;
MULTI: M U L T I;
BY: B Y;
READ: R E A D;
WRITE: W R I T E;
DESCRIPTION: D E S C R I P T I O N;
DISPLAY: D I S P L A Y;
ACTIVITY: A C T I V I T Y;
CONDITION: C O N D I T I O N;
OFF: O F F;
USERS: U S E R S;
GROUPS: G R O U P S;
// Multi-user task completion: `participants …`, `decide by …`, `await all users`.
DECIDE: D E C I D E;
CONSENSUS: C O N S E N S U S;
MAJORITY: M A J O R I T Y;
// MORE_KW: `more` is a reserved lexer command name in ANTLR.
MORE_KW: M O R E;
THAN: T H A N;
HALF: H A L F;
MOST: M O S T;
CHOSEN: C H O S E N;
THRESHOLD: T H R E S H O L D;
// PERCENT_KW is the WORD "percent"; PERCENT is the '%' operator.
PERCENT_KW: P E R C E N T;
VOTES: V O T E S;
VETO: V E T O;
FALLBACK: F A L L B A C K;
PARTICIPANTS: P A R T I C I P A N T S;
AWAIT: A W A I T;
// `auto assign single user` on a user task (AutoAssignSingleTargetUser).
AUTO: A U T O;
ASSIGN: A S S I G N;
// `repeat every 1 day at most 5 times` on a non-interrupting timer
// (Workflows$LinearRecurrence, ako/mxcli#1716). Words, so still usable as names.
REPEAT: R E P E A T;
EVERY: E V E R Y;
TIMES: T I M E S;

// Data transformer tokens
DATA: D A T A;
// CAPTURE is only ever part of CHANGE DATA CAPTURE; it is in the `keyword` rule
// so `capture` stays usable as an element name (the ako/mxcli#2389 lesson).
CAPTURE: C A P T U R E;
TRANSFORM: T R A N S F O R M;
TRANSFORMER: T R A N S F O R M E R;
TRANSFORMERS: T R A N S F O R M E R S;
JSLT: J S L T;
XSLT: X S L T;
RECORDS: R E C O R D S;
NOTIFY: N O T I F Y;
PAUSE: P A U S E;
UNPAUSE: U N P A U S E;
ABORT: A B O R T;
RETRY: R E T R Y;
RESTART: R E S T A R T;
LOCK: L O C K;
UNLOCK: U N L O C K;
REASON: R E A S O N;
OPEN: O P E N;
COMPLETE_TASK: C O M P L E T E WS+ T A S K
             | C O M P L E T E '_' T A S K /* @alias MDL-DEPR020 */;

// `<unbound>`: a text-template parameter with no binding yet, `{1} = <unbound>`.
// One token rather than `<` IDENTIFIER `>` so the word stays an ordinary
// identifier everywhere else (an attribute may be called Unbound), and so no
// other word in angle brackets parses as it. Longest match beats LESS_THAN.
// `describe` prints it for a stored parameter with no binding — normal in a
// building block (ako/mxcli#2181).
UNBOUND_PARAM: '<' U N B O U N D '>';

// =============================================================================
// COMPARISON OPERATORS (multi-char before single-char)
// =============================================================================

NOT_EQUALS: '<>' | '!=';
LESS_THAN_OR_EQUAL: '<=';
GREATER_THAN_OR_EQUAL: '>=';
EQUALS: '=';
LESS_THAN: '<';
GREATER_THAN: '>';

// =============================================================================
// ARITHMETIC OPERATORS
// =============================================================================

PLUS: '+';
MINUS: '-';
STAR: '*';
SLASH: '/';
PERCENT: '%';
MOD: M O D;
DIV: D I V;

// =============================================================================
// PUNCTUATION
// =============================================================================

SEMICOLON: ';';
// A trailing comma is allowed in every bracketed list, under every language
// version (ADR-0010 R11): `(A: String(200),)`, `{ Method: get, }`. It is
// dropped here rather than written into each list rule, so it is one rule for
// every list, and so a list's error messages stay LL(1): with `(COMMA x)*
// COMMA?` in the parser, an unknown item after a comma is reported as "no
// viable alternative" instead of naming what the list expects.
TRAILING_COMMA: ',' {p.isTrailingComma()}? -> skip;
COMMA: ',';
DOT: '.';
LPAREN: '(';
RPAREN: ')';
LBRACE: '{';
RBRACE: '}';
LBRACKET: '[';
RBRACKET: ']';
COLON: ':';
AT: '@';
PIPE: '|';
DOUBLE_COLON: '::';
ARROW: '->';
QUESTION: '?';
HASH: '#';

// =============================================================================
// LITERALS
// =============================================================================

// Mendix token: [%TokenName%] or [%'literal'%]
MENDIX_TOKEN: '[%' .*? '%]';

// String literals, single-quoted. `''` is an apostrophe under every language
// version. Under mdl 0 a backslash also escapes the next character (`\'`,
// `\n`, `\\`, …); from mdl 1 it is an ordinary character, as in a Mendix
// expression, so `'C:\temp'` is the path it looks like (ADR-0010 R11). Which
// rule applies is fixed by the stream the script is lexed from: see
// StrictEscapeStream.
STRING_LITERAL
    : '\'' ( ~['\\] | '\'\'' | '\\' {!HasStrictEscapes(p.GetInputStream())}? . | '\\' {HasStrictEscapes(p.GetInputStream())}? )* '\''
    ;

// Dollar-quoted string literal (PostgreSQL style) for embedding code blocks
// Supports: $$ ... $$ for multi-line code blocks (Java, SQL, etc.)
DOLLAR_STRING
    : '$$' .*? '$$'
    ;

// Number literal (integer or decimal)
// Note: no leading '-' here — negation is handled by unaryExpression in the parser.
// Including '-' in the lexer caused greedy tokenisation of e.g. `$x -2` as
// VARIABLE NUMBER_LITERAL(-2) instead of VARIABLE MINUS NUMBER_LITERAL(2).
NUMBER_LITERAL
    : DIGIT+ ('.' DIGIT+)? ([eE] [+-]? DIGIT+)?
    ;

// =============================================================================
// IDENTIFIERS (must come last)
// =============================================================================

// Variable identifier: $name (allows multi-character names)
VARIABLE: '$' ID_BODY+;

// Standard identifier (must come before HYPHENATED_ID)
IDENTIFIER: ID_START ID_BODY*;

// Hyphenated identifier: starts-with, ends-with (for XPath functions)
// Must contain at least one hyphen, and every hyphen must be followed by a
// letter or underscore. A hyphen followed by a digit, a `$`, a space or
// nothing is a minus: Studio Pro stores expressions as typed, so
// `$P/Offset-1` and `($I/OEE-$B/OEE)` are ordinary stored text, and when this
// rule also matched `Offset-1` / `OEE-` their describe output did not parse.
HYPHENATED_ID: ID_START ID_BODY* ('-' ID_START ID_BODY*)+;

// Quoted identifier: "double-quoted" (ANSI SQL) or `backtick` (MySQL) style
QUOTED_IDENTIFIER
    : '"' ~["\r\n]* '"'
    | '`' ~[`\r\n]* '`'
    ;

// =============================================================================
// FRAGMENTS (building blocks, not tokens)
// =============================================================================

fragment ID_START: [a-zA-Z_];
fragment ID_BODY: [a-zA-Z0-9_];
fragment DIGIT: [0-9];

// Case-insensitive letter fragments
fragment A: [aA];
fragment B: [bB];
fragment C: [cC];
fragment D: [dD];
fragment E: [eE];
fragment F: [fF];
fragment G: [gG];
fragment H: [hH];
fragment I: [iI];
fragment J: [jJ];
fragment K: [kK];
fragment L: [lL];
fragment M: [mM];
fragment N: [nN];
fragment O: [oO];
fragment P: [pP];
fragment Q: [qQ];
fragment R: [rR];
fragment S: [sS];
fragment T: [tT];
fragment U: [uU];
fragment V: [vV];
fragment W: [wW];
fragment X: [xX];
fragment Y: [yY];
fragment Z: [zZ];
