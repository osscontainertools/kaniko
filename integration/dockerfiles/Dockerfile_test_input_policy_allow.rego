package docker

default allow := false

allow if {
	input.local
}

allow if {
	input.http.host == "127.0.0.1"
}

deny contains msg if {
	not allow
	msg := "input denied by policy"
}
