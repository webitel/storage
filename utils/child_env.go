package utils

// ChildEnv is the environment for helper processes (ffmpeg, ffprobe). A nil
// cmd.Env inherits the whole service environment, secrets included, and they
// need none of it: exec.Command resolves the binary path in this process.
func ChildEnv() []string {
	return []string{}
}
