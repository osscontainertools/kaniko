package docker

default allow := false

allow if {
	input.local
}

allow if {
	input.image.repo == "alpine"
}

deny contains msg if {
	not allow
	msg := "image denied by policy"
}
