group "default" {
  targets = ["release"]
}

group "release" {
  targets = ["app", "tools"]
}

target "app" {
  target      = "app"
  destination = ["registry.example.com/app:latest"]
}

target "tools" {
  target      = "tools"
  destination = ["registry.example.com/tools:latest"]
}

target "debug" {
  target      = "app"
  destination = ["registry.example.com/app:debug"]
}
