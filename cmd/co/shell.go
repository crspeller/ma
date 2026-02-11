package main

import "fmt"

const AutoCDMarker = "__CO_CD__:"

func printAutoCD(path string) {
	fmt.Printf("%s%s\n", AutoCDMarker, path)
}

// BashZshWrapper returns a shell wrapper function for bash/zsh
func BashZshWrapper(binaryPath string) string {
	return fmt.Sprintf(`co() {
    local output exit_code
    output="$(%s "$@")"
    exit_code=$?
    local cd_dir=""
    while IFS= read -r line; do
        if [[ "$line" == __CO_CD__:* ]]; then
            cd_dir="${line#__CO_CD__:}"
        else
            printf '%%s\n' "$line"
        fi
    done <<< "$output"
    if [[ -n "$cd_dir" ]]; then
        cd "$cd_dir"
    fi
    return $exit_code
}`, binaryPath)
}

// FishWrapper returns a shell wrapper function for fish
func FishWrapper(binaryPath string) string {
	return fmt.Sprintf(`function co
    set -l output (%s $argv)
    set -l exit_code $status
    set -l cd_dir ""
    for line in $output
        if string match -q "__CO_CD__:*" $line
            set cd_dir (string replace "__CO_CD__:" "" $line)
        else
            echo $line
        end
    end
    if test -n "$cd_dir"
        cd $cd_dir
    end
    return $exit_code
end`, binaryPath)
}
