## Summary

- What does this PR change and why?

## Verification

- [ ] `make vet` passes with zero warnings
- [ ] `make test` (`go test -race -count=1 ./...`) passes
- [ ] `make swift` (`swift build -c release`) passes (if touching `macos/GDGMenuBar`)
- [ ] No hardcoded personal paths, usernames, or secrets introduced
- [ ] Security invariants preserved (fail-closed defaults, UDS-only control mutations, tool annotation contract)
