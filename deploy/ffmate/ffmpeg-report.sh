#!/bin/bash
set -eu

overwrite=false
if [[ "${1-}" == --patool-overwrite ]]; then
    overwrite=true
    shift
fi

output=''
output_path=''
named_output='^.+-(compress|sample)-(gpu|cpu)-(h264|h265|av1)(-[0-9]+)?\.(mp4|mkv)$'
args=("$@")
for index in "${!args[@]}"; do
    argument=${args[$index]}
    if [[ "$argument" == /downloads/* ]]; then
        output=${argument##*/}
        output_path=$argument
        output_index=$index
    fi
done

if [[ "$output" =~ ^(compressed|sample)-[a-z0-9]+-[A-Z2-7]{26}\.mp4$ ]]; then
    export FFREPORT="file=/job-logs/${output}.log:level=32"
elif [[ "$output" =~ $named_output ]]; then
    # Hash paths so spaces, colons and percent signs cannot alter FFREPORT syntax.
    digest=$(printf '%s' "$output_path" | sha256sum)
    export FFREPORT="file=/job-logs/${digest%% *}.log:level=32"
fi

if [[ "$overwrite" == true ]]; then
    [[ "$output" =~ $named_output ]] || exit 2
    stage_dir=$(mktemp -d -- "${output_path%/*}/.patool-compress.XXXXXXXX")
    trap 'rm -rf -- "$stage_dir"' EXIT
    staged_output="$stage_dir/result.${output##*.}"
    args[$output_index]="$staged_output"
    /usr/bin/ffmpeg "${args[@]}"
    mv -T -- "$staged_output" "$output_path"
else
    exec /usr/bin/ffmpeg "$@"
fi
