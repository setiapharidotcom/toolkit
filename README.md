# toolkit

Kumpulan aplikasi CLI sederhana berbasis Go.

## Struktur

- `cmd/generate-password` — generator password ala 1password.com (`random`, `memorable`, `pin`)
- `cmd/bcrypt` — generator dan verifier hash bcrypt
- `cmd/sysmon` — monitor suhu CPU, GPU, SSD, memori, disk, fan/daya, dan network secara realtime
- `scripts/build.sh` — build semua binary ke folder `dist/`
- `scripts/deploy.sh` — build lalu install binary ke `~/.local/bin` (bisa override via env `LOCAL_BIN`)

## Build & Deploy Lokal

```bash
# Build saja ke dist/
./scripts/build.sh

# Build dan deploy ke ~/.local/bin
./scripts/deploy.sh
```

## Penggunaan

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

# Bash autocomplete (tambahkan ke ~/.bashrc)
source <(generate-password completion bash)
```

### `bcrypt`

```bash
# Generate hash
bcrypt generate "secret"
bcrypt generate -cost 12 "secret"
echo -n "secret" | bcrypt generate
bcrypt generate            # prompt password tersembunyi

# Verify hash (exit code 0 = match, 1 = mismatch)
bcrypt verify "secret" '$2a$10$...'
bcrypt verify '$2a$10$...' # prompt password tersembunyi
bcrypt verify -q "secret" '$2a$10$...'

# Bash autocomplete (tambahkan ke ~/.bashrc)
source <(bcrypt completion bash)
```

### `sysmon`

```bash
# Monitor realtime (default: refresh tiap 1 detik)
sysmon

# Custom interval refresh
sysmon -i 2s

# Snapshot sekali saja (tanpa loop)
sysmon -1
sysmon -1 -no-color

# Bash autocomplete (tambahkan ke ~/.bashrc)
source <(sysmon completion bash)
```
