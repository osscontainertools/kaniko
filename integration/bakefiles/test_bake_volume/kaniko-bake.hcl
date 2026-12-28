group "default" {
  targets = ["first", "second"]
}

target "first" {
  target      = "first"
  destination = ["test_bake_volume_first:latest"]
}

target "second" {
  target      = "second"
  destination = ["test_bake_volume_second:latest"]
}
