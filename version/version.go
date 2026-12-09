package version

import "fmt"

const VERSION string = "v0.0.1"

func ReleaseArtifact(name string) string {
	return fmt.Sprintf("https://github.com/kaloriequeen/lookout/releases/download/%s/%s", VERSION, name)
}
