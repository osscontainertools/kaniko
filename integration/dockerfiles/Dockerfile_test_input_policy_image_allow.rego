package docker

default allow := false

allow if input.local
# -repo can place alpine under a namespace
allow if input.image.repo == "alpine"
allow if endswith(input.image.repo, "/alpine")

decision := {"allow": allow}
