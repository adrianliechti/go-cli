package highlight

import (
	"strings"
	"sync"
)

const cComments = "/* */"

var at = map[byte]Class{'@': Meta}

const scriptWords = "as async await break case catch class const continue debugger default delete do else export extends finally for from function get if import in instanceof let new of return set static super switch this throw try typeof var void while with yield"

const typeWords = " abstract asserts declare enum implements infer interface is keyof namespace override private protected public readonly satisfies type unique"

const scriptConstants = "true false null undefined NaN Infinity"

const cWords = "alignas alignof asm auto break case const continue default do else enum extern for goto if inline register restrict return sizeof static static_assert struct switch thread_local typedef typeof union volatile while"

const cTypes = "bool char double float int long short signed unsigned void size_t ssize_t ptrdiff_t int8_t int16_t int32_t int64_t uint8_t uint16_t uint32_t uint64_t uintptr_t intptr_t wchar_t"

// table is a function so that a program only pays for it when it shows code.
func table() []*language {
	return []*language{
		{
			names:    "bash sh shell zsh ksh fish",
			comments: "#", multi: `"`, raw: "' `",
			keywords: "if then else elif fi case esac for select while until do done in function time return break continue exit export local readonly declare typeset set unset shift trap source alias eval exec",
			letters:  "-./~+:@%,", sigils: map[byte]Class{'$': Variable},
			spaced: true, commands: true, line: heredocLine,
		},
		{names: "console shell-session shellsession terminal", scan: scanConsole},
		{
			names:    "go golang",
			comments: "//", block: cComments, quotes: `" '`, raw: "`",
			keywords:  "break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var",
			types:     "any bool byte comparable complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr",
			constants: "true false nil iota",
		},
		{
			names:    "javascript js jsx mjs cjs node",
			comments: "//", block: cComments, quotes: `" '`, multi: "`",
			keywords: scriptWords, constants: scriptConstants,
			letters: "$#", sigils: at, capitals: true, regex: true, jsx: true,
		},
		{
			names:    "typescript ts mts cts",
			comments: "//", block: cComments, quotes: `" '`, multi: "`",
			keywords:  scriptWords + typeWords,
			types:     "any bigint boolean never number object string symbol unknown",
			constants: scriptConstants,
			letters:   "$#", sigils: at, capitals: true, regex: true,
		},
		{
			names:    "tsx",
			comments: "//", block: cComments, quotes: `" '`, multi: "`",
			keywords:  scriptWords + typeWords,
			types:     "any bigint boolean never number object string symbol unknown",
			constants: scriptConstants,
			letters:   "$#", sigils: at, capitals: true, regex: true, jsx: true,
		},
		{
			names:    "json jsonc json5 jsonl ndjson",
			comments: "//", block: cComments, quotes: `" '`, constants: "true false null", keyed: true,
		},
		{
			names:    "python py pyi python3 starlark bzl",
			comments: "#", quotes: `" '`, multi: `""" '''`,
			keywords:  "and as assert async await break case class continue def del elif else except finally for from global if import in is lambda match nonlocal not or pass raise return try while with yield",
			types:     "bool bytes complex dict float frozenset int list object set str tuple type",
			constants: "True False None self cls",
			sigils:    at, capitals: true,
		},
		{
			names:    "rust rs",
			comments: "//", block: cComments, quotes: "'", multi: `"`, raw: `r#" r##" r"`,
			keywords:  "as async await break const continue crate dyn else enum extern fn for if impl in let loop match mod move mut pub ref return static struct super trait type union unsafe use where while",
			types:     "bool char f32 f64 i8 i16 i32 i64 i128 isize str u8 u16 u32 u64 u128 usize",
			constants: "true false self",
			capitals:  true, lifetimes: true, line: attributeLine,
		},
		{names: "c h", comments: "//", block: cComments, quotes: `" '`, keywords: cWords, types: cTypes, constants: "true false NULL nullptr", line: attributeLine},
		{
			names:    "cpp c++ cc cxx hpp hh hxx objective-c objc cuda arduino",
			comments: "//", block: cComments, quotes: `" '`,
			keywords: cWords + " catch class concept const_cast consteval constexpr constinit co_await co_return co_yield decltype delete dynamic_cast explicit export final friend mutable namespace new noexcept operator override private protected public reinterpret_cast requires static_cast template this throw try typeid typename using virtual",
			types:    cTypes, constants: "true false NULL nullptr",
			sigils: at, capitals: true, line: attributeLine,
		},
		{
			names:    "csharp cs c#",
			comments: "//", block: cComments, quotes: `" '`, multi: `"""`, raw: `@" $@"`,
			keywords:  "abstract add as async await base break case catch checked class const continue default delegate do else enum event explicit extern finally fixed for foreach get global goto if implicit in init interface internal is lock namespace new not operator or out override params partial private protected public readonly record ref remove required return sealed set sizeof stackalloc static struct switch this throw try typeof unchecked unsafe using value var virtual volatile when where while with yield",
			types:     "bool byte char decimal double dynamic float int long nint nuint object sbyte short string uint ulong ushort void",
			constants: "true false null", capitals: true, line: attributeLine,
		},
		{
			names:    "java",
			comments: "//", block: cComments, quotes: `" '`, multi: `"""`,
			keywords:  "abstract assert break case catch class const continue default do else enum extends final finally for goto if implements import instanceof interface native new non-sealed package permits private protected public record return sealed static strictfp super switch synchronized this throw throws transient try var volatile while yield",
			types:     "boolean byte char double float int long short void",
			constants: "true false null", sigils: at, capitals: true,
		},
		{
			names:    "kotlin kt kts",
			comments: "//", block: cComments, quotes: `" '`, raw: `"""`,
			keywords:  "abstract actual annotation as break by catch class companion const constructor continue crossinline data do else enum expect external final finally for fun get if import in infix init inline inner interface internal is lateinit noinline object open operator out override package private protected public reified return sealed set super suspend tailrec this throw try typealias val var vararg when where while",
			constants: "true false null", sigils: at, capitals: true,
		},
		{
			names:    "groovy gradle",
			comments: "//", block: cComments, quotes: `" '`, multi: `""" '''`,
			keywords:  "abstract as assert break case catch class continue def default do else enum extends final finally for if implements import in instanceof interface new package private protected public return static super switch this throw throws trait try var while",
			types:     "boolean byte char double float int long short void",
			constants: "true false null", sigils: at, capitals: true,
		},
		{
			names:    "scala sc sbt",
			comments: "//", block: cComments, quotes: `"`, raw: `"""`,
			keywords:  "abstract case catch class def derives do else end enum export extends extension final finally for given if implicit import inline lazy match new object opaque open override package private protected return sealed super then this throw trait transparent try type using val var while with yield",
			constants: "true false null", sigils: at, capitals: true,
		},
		{
			names:    "swift",
			comments: "//", block: cComments, quotes: `"`, multi: `"""`,
			keywords:  "actor any as associatedtype async await break case catch class continue convenience default defer deinit do else enum extension fallthrough fileprivate final for func get guard if import in indirect infix init inout internal is lazy let mutating nonisolated nonmutating open operator optional override postfix prefix private protocol public repeat required rethrows return set some static struct subscript super switch throw throws try typealias unowned var weak where while willSet didSet",
			constants: "true false nil self Self",
			sigils:    map[byte]Class{'@': Meta, '#': Meta}, capitals: true,
		},
		{
			names:    "dart",
			comments: "//", block: cComments, quotes: `" '`, multi: `""" '''`,
			keywords:  "abstract as assert async await base break case catch class const continue covariant default deferred do else enum export extends extension external factory final finally for get if implements import in interface is late library mixin new on operator part required rethrow return sealed set show static super switch sync this throw try typedef var when while with yield",
			types:     "bool double dynamic int num void",
			constants: "true false null", sigils: at, capitals: true,
		},
		{
			names:    "php",
			comments: "// #", block: cComments, multi: `" '`,
			keywords:  "abstract and as break callable case catch class clone const continue declare default do echo else elseif enum extends final finally fn for foreach function global goto if implements include include_once instanceof insteadof interface match namespace new or print private protected public readonly require require_once return static switch throw trait try use var while xor yield",
			types:     "array bool float int iterable mixed never object string void",
			constants: "true false null self parent", sigils: map[byte]Class{'$': Variable}, capitals: true, line: attributeLine,
		},
		{
			names:    "ruby rb rake gemfile",
			comments: "#", multi: `" '`,
			keywords:  "alias and begin break case class def defined? do else elsif end ensure extend for if in include loop module next not or prepend private protected public raise redo require require_relative rescue retry return super then undef unless until when while yield attr_accessor attr_reader attr_writer",
			constants: "true false nil self", letters: "?!",
			sigils: map[byte]Class{'@': Variable, '$': Variable, ':': Constant}, capitals: true,
		},
		{
			names:    "elixir ex exs",
			comments: "#", quotes: "'", multi: `""" "`,
			keywords:  "after alias and case catch cond def defdelegate defexception defguard defimpl defmacro defmodule defp defprotocol defstruct do else end fn for if import in not or quote raise receive require rescue super try unless unquote use when with",
			constants: "true false nil", letters: "?!",
			sigils: map[byte]Class{'@': Meta, ':': Constant}, capitals: true,
		},
		{
			names:    "lua",
			comments: "--", block: "--[[ ]]", quotes: `" '`, raw: "[[",
			keywords:  "and break do else elseif end for function goto if in local not or repeat return then until while",
			constants: "true false nil self",
		},
		{
			names:    "perl pl pm",
			comments: "#", multi: `" '`, spaced: true,
			keywords: "and bless cmp defined delete die do each else elsif eq for foreach if last local my ne next no not or our package print redo require return say shift sub unless until use while",
			sigils:   map[byte]Class{'$': Variable, '@': Variable, '%': Variable},
		},
		{
			names:    "r",
			comments: "#", multi: `" '`,
			keywords:  "break else for function if in library next repeat require return while",
			constants: "TRUE FALSE NULL NA NaN Inf", letters: ".",
		},
		{
			names:    "julia jl",
			comments: "#", block: "#= =#", multi: `""" "`, quotes: "'",
			keywords:  "abstract baremodule begin break catch const continue do else elseif end export finally for function global if import in isa let local macro module mutable primitive quote return struct try using where while",
			constants: "true false nothing missing", sigils: map[byte]Class{'@': Meta, ':': Constant}, capitals: true, letters: "!",
			lifetimes: true,
		},
		{
			names:    "haskell hs elm",
			comments: "--", block: "{- -}", quotes: `" '`,
			keywords:  "as case class data deriving do else family forall foreign hiding if import in infix infixl infixr instance let module newtype of qualified then type where",
			constants: "True False", capitals: true, letters: "'", lifetimes: true,
		},
		{
			names:    "ocaml ml fsharp fs f#",
			comments: "//", block: "(* *)", quotes: "'", multi: `"`,
			keywords:  "and as assert begin class constraint do done downto else end exception external for fun function functor if in include inherit initializer lazy let match member method module mutable namespace new object of open or override private rec sig struct then to try type use val virtual when while with yield",
			types:     "bool bytes char exn float int list option string unit",
			constants: "true false", capitals: true, letters: "'", lifetimes: true,
		},
		{
			names:    "zig",
			comments: "//", quotes: `" '`,
			keywords:  "align allowzero and anyframe anytype asm async await break callconv catch comptime const continue defer else enum errdefer error export extern fn for if inline linksection noalias nosuspend opaque or orelse packed pub resume return struct suspend switch test threadlocal try union unreachable usingnamespace var volatile while",
			types:     "anyerror anyopaque bool comptime_float comptime_int f16 f32 f64 f128 i8 i16 i32 i64 i128 isize noreturn type u8 u16 u32 u64 u128 usize void",
			constants: "true false null undefined", sigils: at, capitals: true,
		},
		{
			names:    "sql mysql postgresql postgres plpgsql sqlite psql tsql",
			comments: "--", block: cComments, raw: "'", quotes: "\" `", fold: true,
			keywords:  "add all alter and any as asc begin between by cascade case cast check collate column commit conflict constraint create cross current database declare default delete desc distinct do drop each else end except exists explain fetch filter first for foreign from full function grant group having if ilike in index inner insert intersect into is join key last lateral left like limit natural not nothing offset on only or order outer over partition primary procedure recursive references rename replace returning returns revoke right rollback row rows schema select set table temporary then to transaction trigger truncate union unique update using values view when where window with",
			types:     "array bigint bigserial blob boolean bool bytea char date datetime decimal double float int integer interval json jsonb numeric precision real serial smallint text time timestamp timestamptz tinyint uuid varchar",
			constants: "true false null",
		},
		{
			names:    "powershell ps1 pwsh psm1",
			comments: "#", block: "<# #>", multi: `"`, raw: "'", fold: true,
			keywords:  "begin break catch class continue data do dynamicparam else elseif end enum exit filter finally for foreach from function if in param process return switch throw trap try until using while",
			constants: "$true $false $null", letters: "-", sigils: map[byte]Class{'$': Variable},
		},
		{names: "batch bat cmd", comments: "::", quotes: `"`, fold: true, keywords: "call cd copy del do echo else endlocal exit for goto if in mkdir not off on pause popd pushd rem set setlocal shift start"},
		{names: "html htm xhtml vue svelte astro razor handlebars hbs", block: "<!-- -->", scan: scanHTML},
		{names: "xml svg xsd xsl plist rss csproj", block: "<!-- -->", scan: scanHTML},
		{names: "css", block: cComments, quotes: `" '`, scan: scanCSS},
		{names: "scss sass less", comments: "//", block: cComments, quotes: `" '`, scan: scanCSS},
		{
			names:    "yaml yml",
			comments: "#", spaced: true, multi: `"`, raw: "'", keyed: true,
			constants: "true false null ~ yes no on off", letters: "-./", sigils: map[byte]Class{'&': Meta, '*': Meta, '!': Meta},
			line: yamlLine,
		},
		{names: "toml", comments: "#", quotes: `" '`, multi: `"""`, raw: "'''", constants: "true false", letters: "-", line: iniLine},
		{names: "ini conf cfg properties env dotenv editorconfig gitconfig systemd", comments: "# ;", spaced: true, quotes: `"`, constants: "true false yes no on off", letters: "-./", line: iniLine},
		{
			names:    "dockerfile docker containerfile",
			comments: "#", spaced: true, quotes: `" '`,
			keywords: "ADD ARG AS CMD COPY ENTRYPOINT ENV EXPOSE FROM HEALTHCHECK LABEL ONBUILD RUN SHELL STOPSIGNAL USER VOLUME WORKDIR",
			letters:  "-./", sigils: map[byte]Class{'$': Variable},
		},
		{
			names:    "makefile make mk mak",
			comments: "#", spaced: true, quotes: `" '`,
			keywords: "define else endef endif export ifdef ifeq ifndef ifneq include override unexport vpath",
			letters:  "-./", sigils: map[byte]Class{'$': Variable}, line: makeLine,
		},
		{
			names:    "nginx caddyfile",
			comments: "#", spaced: true, quotes: `" '`,
			keywords: "events http if include listen location map proxy_pass return rewrite root server server_name set upstream",
			letters:  "-./", sigils: map[byte]Class{'$': Variable, '@': Meta}, constants: "on off",
		},
		{
			names:    "hcl terraform tf tfvars bicep",
			comments: "# //", block: cComments, quotes: `"`,
			keywords:  "check data dynamic ephemeral for for_each if import in locals module moved output param provider removed resource targetScope terraform type variable",
			types:     "any bool list map number object set string tuple",
			constants: "true false null", letters: "-",
		},
		{
			names:    "nix",
			comments: "#", block: cComments, multi: `"`, raw: "''",
			keywords:  "assert else if in inherit let or rec then with",
			constants: "true false null", letters: "-'",
		},
		{
			names:    "graphql gql",
			comments: "#", quotes: `"`, multi: `"""`,
			keywords:  "directive enum extend fragment implements input interface mutation on query scalar schema subscription type union",
			types:     "Boolean Float ID Int String",
			constants: "true false null", sigils: map[byte]Class{'$': Variable, '@': Meta}, capitals: true,
		},
		{
			names:    "protobuf proto",
			comments: "//", block: cComments, quotes: `" '`,
			keywords:  "enum extend extensions import map message oneof option optional package public repeated required reserved returns rpc service stream syntax to",
			types:     "bool bytes double fixed32 fixed64 float int32 int64 sfixed32 sfixed64 sint32 sint64 string uint32 uint64",
			constants: "true false", capitals: true,
		},
		{names: "markdown md mdx", scan: scanMarkdown},
		{names: "diff patch udiff", scan: scanDiff},
	}
}

var index struct {
	sync.Once
	languages map[string]*language
}

func find(name string) *language {
	index.Do(func() {
		index.languages = map[string]*language{}
		for _, l := range table() {
			for name := range strings.FieldsSeq(l.names) {
				index.languages[name] = l
			}
		}
	})
	return index.languages[strings.ToLower(strings.TrimPrefix(name, "."))]
}

// attributeLine scans a directive such as #include or #[derive(Debug)].
func attributeLine(s *scanner) bool {
	rest := s.rest()
	if rest[0] != '#' && !strings.HasPrefix(rest, "<?") {
		return false
	}
	line := rest[:lineLength(rest)]
	if strings.HasPrefix(line, "#[") || strings.HasPrefix(line, "#![") {
		s.emit(Meta, through(line, "]"))
		return true
	}
	n := 1 + leading(line[1:], "? ")
	n += wordLength(line[n:], "")
	if n == 1 || line[0] == '#' && s.comments != "//" {
		return false
	}
	s.emit(Meta, n)
	if path := strings.TrimSpace(line[n:]); strings.HasPrefix(path, "<") && strings.HasSuffix(path, ">") {
		s.emit(Plain, leading(line[n:], " \t"))
		s.emit(String, len(path))
	}
	return true
}

// makeLine scans the target of a rule or the name of a variable.
func makeLine(s *scanner) bool {
	line := s.rest()[:lineLength(s.rest())]
	if s.before() == '\t' {
		s.embed(len(line), find("sh"))
		return true
	}
	n := strings.IndexAny(line, ":=")
	if n <= 0 || line[0] == '#' {
		return false
	}
	class := Function
	if line[n] == '=' || strings.HasPrefix(line[n:], ":=") {
		class = Variable
	}
	s.emit(class, len(strings.TrimRight(line[:n], " \t?+")))
	return true
}

// heredocLine scans the text after a line with a redirection such as <<END.
func heredocLine(s *scanner) bool {
	if end := s.heredoc; end != "" {
		s.heredoc = ""
		n := 0
		for line := range strings.Lines(s.rest()) {
			if strings.TrimSpace(line) == end {
				break
			}
			n += len(line)
		}
		s.emit(String, n)
		return n > 0
	}
	_, word, found := strings.Cut(s.rest()[:lineLength(s.rest())], "<<")
	if found && !strings.HasPrefix(word, "<") {
		word = strings.TrimLeft(word, "- '\"\\")
		s.heredoc = word[:wordLength(word, "")]
	}
	return false
}
