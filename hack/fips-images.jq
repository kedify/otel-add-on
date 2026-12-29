# Select exact published references from GoReleaser's dist/artifacts.json.
def digest($type; $suffix):
  ($image + $suffix) as $name
  | [.[] | select(.type == $type and .name == $name) | .extra.Digest]
  | if length == 1 and (.[0] // "" | test("^sha256:[0-9a-f]{64}$"))
    then .[0] else error("Expected one published digest for " + $name) end;

{
  amd64: digest("Published Docker Image"; "-amd64-hardened"),
  arm64: digest("Published Docker Image"; "-arm64-hardened"),
  manifest: digest("Docker Manifest"; "-hardened"),
  standard: digest("Docker Manifest"; "")
}
| if ([.[]] | unique | length) == 4 then . else error("Duplicate image digests") end
