target "app" {
  target      = "app"
  test_target = "app-test"
  destination = ["registry.example.com/app:latest"]
}

target "worker" {
  target      = "worker"
  destination = ["registry.example.com/worker:latest"]
}
