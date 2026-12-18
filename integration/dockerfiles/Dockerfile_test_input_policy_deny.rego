package docker

deny contains msg if {
	not input.local
	msg := "input denied by policy"
}
