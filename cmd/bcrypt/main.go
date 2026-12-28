package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
)

func main() {
	exitCode := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	if exitCode != 0 {
		os.Exit(exitCode)
	}
}

func run(args []string, stdin *os.File, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stdout)
		return 0
	}

	switch args[0] {
	case "generate", "gen", "hash":
		return runGenerate(args[1:], stdin, stdout, stderr)
	case "verify", "check":
		return runVerify(args[1:], stdin, stdout, stderr)
	case "completion":
		return runCompletion(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "error: unknown command %q (expected: generate, verify, completion)\n", args[0])
		printUsage(stderr)
		return 1
	}
}

func runGenerate(args []string, stdin *os.File, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("bcrypt generate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printGenerateUsage(stdout) }
	cost := fs.Int("cost", bcrypt.DefaultCost, fmt.Sprintf("bcrypt cost (%d-%d)", bcrypt.MinCost, bcrypt.MaxCost))
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1
	}

	if *cost < bcrypt.MinCost || *cost > bcrypt.MaxCost {
		fmt.Fprintf(stderr, "error: cost must be between %d and %d\n", bcrypt.MinCost, bcrypt.MaxCost)
		return 1
	}

	var password string
	var err error
	if fs.NArg() >= 1 {
		password = fs.Arg(0)
	} else {
		password, err = readSecret(stdin, stderr, "Password: ")
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
	}

	hash, err := generateHash(password, *cost)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	fmt.Fprintln(stdout, hash)
	return 0
}

func runVerify(args []string, stdin *os.File, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("bcrypt verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printVerifyUsage(stdout) }
	quiet := fs.Bool("q", false, "quiet mode (only use exit code)")
	quietLong := fs.Bool("quiet", false, "quiet mode (only use exit code)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1
	}

	isQuiet := *quiet || *quietLong
	var password, hash string
	var err error

	switch fs.NArg() {
	case 2:
		password = fs.Arg(0)
		hash = fs.Arg(1)
	case 1:
		hash = fs.Arg(0)
		password, err = readSecret(stdin, stderr, "Password: ")
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
	default:
		fmt.Fprintln(stderr, "error: usage: bcrypt verify [flags] [password] <hash>")
		return 1
	}

	matched := verifyHash(password, hash)
	if matched {
		if !isQuiet {
			fmt.Fprintln(stdout, "MATCH")
		}
		return 0
	}

	if !isQuiet {
		fmt.Fprintln(stdout, "MISMATCH")
	}
	return 1
}

func generateHash(password string, cost int) (string, error) {
	if len(password) > 72 {
		return "", errors.New("password exceeds bcrypt 72-byte limit")
	}
	b, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func verifyHash(password, hash string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func readSecret(stdin *os.File, stderr io.Writer, prompt string) (string, error) {
	fd := int(stdin.Fd())
	if term.IsTerminal(fd) {
		fmt.Fprint(stderr, prompt)
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(stderr)
		if err != nil {
			return "", fmt.Errorf("failed to read password: %w", err)
		}
		return string(b), nil
	}

	reader := bufio.NewReader(stdin)
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("failed to read input: %w", err)
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func runCompletion(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		printCompletionUsage(stdout)
		return 0
	}
	if len(args) != 1 {
		fmt.Fprintln(stderr, "error: usage: bcrypt completion bash")
		return 1
	}
	switch args[0] {
	case "bash":
		fmt.Fprint(stdout, bashCompletionScript)
		return 0
	default:
		fmt.Fprintf(stderr, "error: unknown shell %q (expected: bash)\n", args[0])
		return 1
	}
}

const bashCompletionScript = `_bcrypt_completions() {
  local cur prev first opts
  cur="${COMP_WORDS[COMP_CWORD]}"
  prev="${COMP_WORDS[COMP_CWORD-1]}"
  first="${COMP_WORDS[1]:-}"

  case "${prev}" in
    -cost)
      return 0
      ;;
  esac

  local commands="generate gen hash verify check completion help"
  local generate_flags="-cost -h --help"
  local verify_flags="-q -quiet -h --help"

  if [[ ${COMP_CWORD} -eq 1 ]]; then
    if [[ "${cur}" == -* ]]; then
      opts="-h --help"
    else
      opts="${commands}"
    fi
    COMPREPLY=( $(compgen -W "${opts}" -- "${cur}") )
    return 0
  fi

  case "${first}" in
    generate|gen|hash)
      if [[ "${cur}" == -* ]]; then
        opts="${generate_flags}"
      else
        return 0
      fi
      ;;
    verify|check)
      if [[ "${cur}" == -* ]]; then
        opts="${verify_flags}"
      else
        return 0
      fi
      ;;
    completion)
      if [[ ${COMP_CWORD} -eq 2 ]]; then
        opts="bash"
      else
        return 0
      fi
      ;;
    *)
      return 0
      ;;
  esac

  COMPREPLY=( $(compgen -W "${opts}" -- "${cur}") )
}

complete -F _bcrypt_completions bcrypt
`

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `Usage: bcrypt <command> [flags] [args]

Commands:
  generate (gen, hash)   Generate a bcrypt hash
  verify   (check)       Verify a password against a bcrypt hash
  completion             Generate shell completion script (bash)
  help                   Show this help message

Flags for "generate":
  -cost <int>            Hashing cost factor, %d-%d (default: %d)

Flags for "verify":
  -q, -quiet             Quiet mode: suppress MATCH/MISMATCH output (exit 0=match, 1=mismatch)

Note:
  Both single-dash (-flag) and double-dash (--flag) are supported.
  If password is omitted, bcrypt reads from stdin or prompts interactively.
  Passwords longer than 72 bytes are rejected.

Examples:
  bcrypt generate "secret"
  bcrypt generate -cost 12 "secret"
  echo -n "secret" | bcrypt generate
  bcrypt verify "secret" '$2a$10$...'
  bcrypt verify '$2a$10$...'              (prompts for password)
  bcrypt verify -q "secret" '$2a$10$...'   (exit 0=match, 1=mismatch)
`, bcrypt.MinCost, bcrypt.MaxCost, bcrypt.DefaultCost)
}

func printGenerateUsage(w io.Writer) {
	fmt.Fprintf(w, `Usage: bcrypt generate [flags] [password]
Aliases: gen, hash

Generate a bcrypt hash. If [password] is omitted, reads from stdin or prompts interactively.

Flags:
  -cost <int>            Hashing cost factor, %d-%d (default: %d)

Note:
  Passwords longer than 72 bytes are rejected.

Examples:
  bcrypt generate "secret"
  bcrypt generate -cost 12 "secret"
  echo -n "secret" | bcrypt generate
  bcrypt generate
`, bcrypt.MinCost, bcrypt.MaxCost, bcrypt.DefaultCost)
}

func printVerifyUsage(w io.Writer) {
	fmt.Fprintln(w, `Usage: bcrypt verify [flags] [password] <hash>
Alias: check

Verify a password against a bcrypt hash.
Exit code is 0 if matched, 1 if mismatched or on error.

Flags:
  -q, -quiet             Quiet mode: suppress MATCH/MISMATCH output

Examples:
  bcrypt verify "secret" '$2a$10$...'
  bcrypt verify '$2a$10$...'
  bcrypt verify -q "secret" '$2a$10$...'`)
}

func printCompletionUsage(w io.Writer) {
	fmt.Fprintln(w, `Usage: bcrypt completion <shell>

Supported shells:
  bash        Generate Bash completion script

Setup (add to ~/.bashrc):
  source <(bcrypt completion bash)

Or save to bash-completion directory:
  bcrypt completion bash > ~/.local/share/bash-completion/completions/bcrypt`)
}
