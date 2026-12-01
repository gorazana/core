package packagemanager

// Resolve selects the application's frontend manager for npm/pnpm commands
// and npx tool execution.
// Other executable names pass through unchanged. Frontend arguments must be
// fixed CLI tokens, as required by Argv.
func Resolve(root, name string, args ...string) ([]string, error) {
	if name != "npm" && name != "pnpm" && name != "npx" {
		return append([]string{name}, args...), nil
	}
	manager, err := Name(root)
	if err != nil {
		return nil, err
	}
	if name == "npx" {
		if manager == "pnpm" {
			return Argv(manager, append([]string{"exec"}, args...)...), nil
		}
		return Argv("npx", args...), nil
	}
	if manager == "pnpm" && len(args) > 0 && args[0] == "ci" {
		translated := []string{"install", "--frozen-lockfile"}
		for _, arg := range args[1:] {
			if arg != "--no-audit" && arg != "--no-fund" {
				translated = append(translated, arg)
			}
		}
		args = translated
	}
	return Argv(manager, args...), nil
}
