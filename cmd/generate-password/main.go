package main

import (
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"math/big"
	"os"
	"strings"
	"unicode"
)

const (
	lowerChars     = "abcdefghijklmnopqrstuvwxyz"
	upperChars     = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	digitChars     = "0123456789"
	symbolChars    = "!@#$%^&*()-_=+[]{}|;:,.<>?"
	ambiguousChars = "Il1O0"
)

type randomOptions struct {
	length      int
	useUpper    bool
	useNumbers  bool
	useSymbols  bool
	noAmbiguous bool
}

type memorableOptions struct {
	words         int
	separator     string
	capitalize    bool
	includeNumber bool
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	mode := "random"
	hasExplicitMode := false
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "random", "memorable", "pin":
			mode = args[0]
			hasExplicitMode = true
			args = args[1:]
		case "completion":
			return runCompletion(args[1:])
		case "help":
			printUsage()
			return nil
		default:
			return fmt.Errorf("unknown mode %q (expected: random, memorable, pin, completion)", args[0])
		}
	}

	switch mode {
	case "random":
		fs := flag.NewFlagSet("generate-password random", flag.ContinueOnError)
		if hasExplicitMode {
			fs.Usage = printRandomUsage
		} else {
			fs.Usage = printUsage
		}
		length := fs.Int("length", 20, "password length")
		lengthShort := fs.Int("l", 20, "password length (shorthand)")
		numbers := fs.Bool("numbers", true, "include numbers")
		symbols := fs.Bool("symbols", true, "include symbols")
		upper := fs.Bool("upper", true, "include uppercase letters")
		noAmbiguous := fs.Bool("no-ambiguous", false, "exclude ambiguous characters (I, l, 1, O, 0)")
		count := fs.Int("count", 1, "number of passwords to generate")
		countShort := fs.Int("c", 1, "number of passwords to generate (shorthand)")
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}

		finalLen := resolveIntFlag(fs, "length", "l", *length, *lengthShort)
		finalCount := resolveIntFlag(fs, "count", "c", *count, *countShort)
		if finalCount < 1 {
			return errors.New("count must be at least 1")
		}

		opts := randomOptions{
			length:      finalLen,
			useUpper:    *upper,
			useNumbers:  *numbers,
			useSymbols:  *symbols,
			noAmbiguous: *noAmbiguous,
		}
		for i := 0; i < finalCount; i++ {
			pw, err := generateRandom(opts)
			if err != nil {
				return err
			}
			fmt.Println(pw)
		}

	case "memorable":
		fs := flag.NewFlagSet("generate-password memorable", flag.ContinueOnError)
		fs.Usage = printMemorableUsage
		words := fs.Int("words", 4, "number of words")
		wordsShort := fs.Int("w", 4, "number of words (shorthand)")
		sep := fs.String("sep", "-", "word separator")
		capitalize := fs.Bool("capitalize", false, "capitalize each word")
		includeNumber := fs.Bool("include-number", true, "append a random number to one word")
		count := fs.Int("count", 1, "number of passwords to generate")
		countShort := fs.Int("c", 1, "number of passwords to generate (shorthand)")
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}

		finalWords := resolveIntFlag(fs, "words", "w", *words, *wordsShort)
		finalCount := resolveIntFlag(fs, "count", "c", *count, *countShort)
		if finalCount < 1 {
			return errors.New("count must be at least 1")
		}

		opts := memorableOptions{
			words:         finalWords,
			separator:     *sep,
			capitalize:    *capitalize,
			includeNumber: *includeNumber,
		}
		for i := 0; i < finalCount; i++ {
			pw, err := generateMemorable(opts)
			if err != nil {
				return err
			}
			fmt.Println(pw)
		}

	case "pin":
		fs := flag.NewFlagSet("generate-password pin", flag.ContinueOnError)
		fs.Usage = printPinUsage
		length := fs.Int("length", 6, "PIN length")
		lengthShort := fs.Int("l", 6, "PIN length (shorthand)")
		count := fs.Int("count", 1, "number of PINs to generate")
		countShort := fs.Int("c", 1, "number of PINs to generate (shorthand)")
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}

		finalLen := resolveIntFlag(fs, "length", "l", *length, *lengthShort)
		finalCount := resolveIntFlag(fs, "count", "c", *count, *countShort)
		if finalCount < 1 {
			return errors.New("count must be at least 1")
		}

		for i := 0; i < finalCount; i++ {
			pin, err := generatePIN(finalLen)
			if err != nil {
				return err
			}
			fmt.Println(pin)
		}
	}

	return nil
}

func resolveIntFlag(fs *flag.FlagSet, longName, shortName string, longVal, shortVal int) int {
	val := longVal
	fs.Visit(func(f *flag.Flag) {
		if f.Name == shortName {
			val = shortVal
		} else if f.Name == longName {
			val = longVal
		}
	})
	return val
}

func generateRandom(opts randomOptions) (string, error) {
	if opts.length < 4 {
		return "", errors.New("password length must be at least 4")
	}

	filter := func(s string) string {
		if !opts.noAmbiguous {
			return s
		}
		var b strings.Builder
		for _, r := range s {
			if !strings.ContainsRune(ambiguousChars, r) {
				b.WriteRune(r)
			}
		}
		return b.String()
	}

	sets := []string{filter(lowerChars)}
	if opts.useUpper {
		sets = append(sets, filter(upperChars))
	}
	if opts.useNumbers {
		sets = append(sets, filter(digitChars))
	}
	if opts.useSymbols {
		sets = append(sets, symbolChars)
	}

	if opts.length < len(sets) {
		return "", fmt.Errorf("password length must be at least %d to satisfy selected character sets", len(sets))
	}

	var allChars strings.Builder
	for _, s := range sets {
		allChars.WriteString(s)
	}
	pool := allChars.String()

	result := make([]byte, 0, opts.length)
	// Guarantee at least one character from each enabled set.
	for _, s := range sets {
		ch, err := randomChar(s)
		if err != nil {
			return "", err
		}
		result = append(result, ch)
	}
	for len(result) < opts.length {
		ch, err := randomChar(pool)
		if err != nil {
			return "", err
		}
		result = append(result, ch)
	}

	// Fisher-Yates shuffle using crypto/rand.
	for i := len(result) - 1; i > 0; i-- {
		j, err := randomInt(i + 1)
		if err != nil {
			return "", err
		}
		result[i], result[j] = result[j], result[i]
	}

	return string(result), nil
}

func generateMemorable(opts memorableOptions) (string, error) {
	if opts.words < 2 {
		return "", errors.New("memorable password must have at least 2 words")
	}

	chosen := make([]string, opts.words)
	for i := 0; i < opts.words; i++ {
		idx, err := randomInt(len(wordList))
		if err != nil {
			return "", err
		}
		w := wordList[idx]
		if opts.capitalize {
			w = capitalizeWord(w)
		}
		chosen[i] = w
	}

	if opts.includeNumber {
		targetIdx, err := randomInt(len(chosen))
		if err != nil {
			return "", err
		}
		digit, err := randomInt(10)
		if err != nil {
			return "", err
		}
		chosen[targetIdx] = fmt.Sprintf("%s%d", chosen[targetIdx], digit)
	}

	return strings.Join(chosen, opts.separator), nil
}

func generatePIN(length int) (string, error) {
	if length < 3 {
		return "", errors.New("PIN length must be at least 3")
	}
	result := make([]byte, length)
	for i := 0; i < length; i++ {
		ch, err := randomChar(digitChars)
		if err != nil {
			return "", err
		}
		result[i] = ch
	}
	return string(result), nil
}

func randomChar(charset string) (byte, error) {
	idx, err := randomInt(len(charset))
	if err != nil {
		return 0, err
	}
	return charset[idx], nil
}

func randomInt(max int) (int, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0, err
	}
	return int(n.Int64()), nil
}

func capitalizeWord(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

func runCompletion(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		printCompletionUsage()
		return nil
	}
	if len(args) != 1 {
		return errors.New("usage: generate-password completion bash")
	}
	switch args[0] {
	case "bash":
		fmt.Print(bashCompletionScript)
		return nil
	default:
		return fmt.Errorf("unknown shell %q (expected: bash)", args[0])
	}
}

const bashCompletionScript = `_generate_password_completions() {
  local cur prev first opts
  cur="${COMP_WORDS[COMP_CWORD]}"
  prev="${COMP_WORDS[COMP_CWORD-1]}"
  first="${COMP_WORDS[1]:-}"

  case "${prev}" in
    -l|-length|-w|-words|-c|-count|-sep)
      return 0
      ;;
  esac

  local random_flags="-l -length -upper -numbers -symbols -no-ambiguous -c -count -h --help"
  local memorable_flags="-w -words -sep -capitalize -include-number -c -count -h --help"
  local pin_flags="-l -length -c -count -h --help"
  local modes="random memorable pin completion help"

  if [[ ${COMP_CWORD} -eq 1 ]]; then
    if [[ "${cur}" == -* ]]; then
      opts="${random_flags}"
    else
      opts="${modes}"
    fi
    COMPREPLY=( $(compgen -W "${opts}" -- "${cur}") )
    return 0
  fi

  case "${first}" in
    random)
      opts="${random_flags}"
      ;;
    memorable)
      opts="${memorable_flags}"
      ;;
    pin)
      opts="${pin_flags}"
      ;;
    completion)
      if [[ ${COMP_CWORD} -eq 2 ]]; then
        opts="bash"
      else
        return 0
      fi
      ;;
    -*)
      opts="${random_flags}"
      ;;
    *)
      return 0
      ;;
  esac

  COMPREPLY=( $(compgen -W "${opts}" -- "${cur}") )
}

complete -F _generate_password_completions generate-password
`

func printUsage() {
	fmt.Println(`Usage: generate-password [mode] [flags]

Modes (default: random):
  random      Generate a random password (1Password style)
  memorable   Generate a memorable passphrase from random words
  pin         Generate a numeric PIN
  completion  Generate shell completion script (bash)
  help        Show this help message

Flags for "random" (default mode):
  -l, -length <int>       Password length, minimum 4 (default: 20)
  -upper[=bool]           Include uppercase letters A-Z (default: true)
  -numbers[=bool]         Include digits 0-9 (default: true)
  -symbols[=bool]         Include symbols !@#$%^&*()-_=+[]{}|;:,.<>? (default: true)
  -no-ambiguous           Exclude ambiguous characters: I, l, 1, O, 0 (default: false)
  -c, -count <int>        Number of passwords to generate (default: 1)

Flags for "memorable":
  -w, -words <int>        Number of words, minimum 2 (default: 4)
  -sep <string>           Separator between words (default: "-")
  -capitalize             Capitalize the first letter of each word (default: false)
  -include-number[=bool]  Append a random digit (0-9) to one word (default: true)
  -c, -count <int>        Number of passphrases to generate (default: 1)

Flags for "pin":
  -l, -length <int>       PIN length, minimum 3 (default: 6)
  -c, -count <int>        Number of PINs to generate (default: 1)

Note:
  Both single-dash (-flag) and double-dash (--flag) are supported.
  To disable a boolean flag that defaults to true, use =false (e.g. -symbols=false).

Examples:
  generate-password
  generate-password -l 24 -numbers=true -symbols=false
  generate-password -l 16 -no-ambiguous -c 5
  generate-password memorable -w 4 -sep - -capitalize
  generate-password memorable -w 5 -include-number=false
  generate-password pin -l 6 -c 3`)
}

func printRandomUsage() {
	fmt.Println(`Usage: generate-password random [flags]

Generate a random password (1Password style).

Flags:
  -l, -length <int>       Password length, minimum 4 (default: 20)
  -upper[=bool]           Include uppercase letters A-Z (default: true)
  -numbers[=bool]         Include digits 0-9 (default: true)
  -symbols[=bool]         Include symbols !@#$%^&*()-_=+[]{}|;:,.<>? (default: true)
  -no-ambiguous           Exclude ambiguous characters: I, l, 1, O, 0 (default: false)
  -c, -count <int>        Number of passwords to generate (default: 1)

Note:
  To disable a boolean flag that defaults to true, use =false (e.g. -symbols=false).

Examples:
  generate-password random
  generate-password -l 24 -symbols=false
  generate-password -l 16 -no-ambiguous -c 5`)
}

func printMemorableUsage() {
	fmt.Println(`Usage: generate-password memorable [flags]

Generate a memorable passphrase from random words.

Flags:
  -w, -words <int>        Number of words, minimum 2 (default: 4)
  -sep <string>           Separator between words (default: "-")
  -capitalize             Capitalize the first letter of each word (default: false)
  -include-number[=bool]  Append a random digit (0-9) to one word (default: true)
  -c, -count <int>        Number of passphrases to generate (default: 1)

Examples:
  generate-password memorable
  generate-password memorable -w 4 -sep - -capitalize
  generate-password memorable -w 5 -sep _ -include-number=false -c 3`)
}

func printPinUsage() {
	fmt.Println(`Usage: generate-password pin [flags]

Generate a numeric PIN.

Flags:
  -l, -length <int>       PIN length, minimum 3 (default: 6)
  -c, -count <int>        Number of PINs to generate (default: 1)

Examples:
  generate-password pin
  generate-password pin -l 4
  generate-password pin -l 6 -c 3`)
}

func printCompletionUsage() {
	fmt.Println(`Usage: generate-password completion <shell>

Supported shells:
  bash        Generate Bash completion script

Setup (add to ~/.bashrc):
  source <(generate-password completion bash)

Or save to bash-completion directory:
  generate-password completion bash > ~/.local/share/bash-completion/completions/generate-password`)
}
