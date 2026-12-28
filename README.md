# toolkit

A collection of simple Go CLI utilities.

## Structure

- `cmd/generate-password` — 1Password-style password generator (`random`, `memorable`, `pin`)
- `cmd/bcrypt` — bcrypt hash generator and verifier
- `cmd/sysmon` — real-time monitor for CPU, GPU, and SSD temperatures, memory, disk, fans/power, and network
- `scripts/build.sh` — build all binaries into `dist/`
- `scripts/deploy.sh` — build and install binaries into `~/.local/bin` (override with `LOCAL_BIN` env var)

## Build & Local Deploy

```bash
# Build only into dist/
./scripts/build.sh

# Build and deploy to ~/.local/bin
./scripts/deploy.sh
```

## Usage

### `generate-password`

```bash
# Random password (default: length 20, upper+numbers+symbols)
generate-password
generate-password -l 24 -numbers=true -symbols=false
generate-password -l 16 -no-ambiguous -c 5

# Memorable passphrase
generate-password memorable -w 4 -sep - -capitalize
generate-password memorable -w 5 -include-number=false

# PIN
generate-password pin -l 6 -c 3

# Bash autocomplete (add to ~/.bashrc)
source <(generate-password completion bash)
```

### `bcrypt`

```bash
# Generate hash
bcrypt generate "secret"
bcrypt generate -cost 12 "secret"
echo -n "secret" | bcrypt generate
bcrypt generate            # hidden password prompt

# Verify hash (exit code 0 = match, 1 = mismatch)
bcrypt verify "secret" '$2a$10$...'
bcrypt verify '$2a$10$...' # hidden password prompt
bcrypt verify -q "secret" '$2a$10$...'

# Bash autocomplete (add to ~/.bashrc)
source <(bcrypt completion bash)
```

### `sysmon`

```bash
# Real-time monitoring (default: refresh every 1 second)
sysmon

# Custom refresh interval
sysmon -i 2s

# Print a single snapshot and exit
sysmon -1
sysmon -1 -no-color

# Bash autocomplete (add to ~/.bashrc)
source <(sysmon completion bash)
```
