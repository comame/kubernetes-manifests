locals {
  static_sites = {
    registry-dashboard = {
      namespace              = "registry"
      static_image_reference = "registry.comame.dev/static-registry-dashboard:latest"
      repository             = "https://github.com/comame/registry-dashboard"
    }
    clock-ese = {
      namespace              = "comame-xyz"
      static_image_reference = "registry.comame.dev/static-clock-ese:latest"
      repository             = "https://github.com/comame/clock-ese"
    }
    crazybuz = {
      namespace              = "comame-xyz"
      static_image_reference = "registry.comame.dev/static-crazybuz:latest"
      repository             = "https://github.com/comame/CRAZYBUZ"
    }
    comame-xyz = {
      namespace = "comame-xyz"
      static_image_reference = "registry.comame.dev/static-comame-xyz:latest"
      repository             = "https://github.com/comame/comame-xyz"
    }
  }
}

resource "helm_release" "static_site" {
  for_each = local.static_sites

  name             = each.key
  chart            = "${path.module}/../charts/static-site"
  namespace        = each.value.namespace
  create_namespace = false

  values = [
    yamlencode({
      nginxImage           = "nginx:1.31.10"
      appName              = each.key
      namespace            = each.value.namespace
      staticImageReference = each.value.static_image_reference
      repository           = each.value.repository
    })
  ]
}
