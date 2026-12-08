locals {
  static_sites = {
    registry-dashboard = {
      namespace  = "registry"
      image      = "registry.comame.dev/static-registry-dashboard"
      repository = "https://github.com/comame/registry-dashboard"
    }
    clock-ese = {
      namespace  = "comame-xyz"
      image      = "registry.comame.dev/static-clock-ese"
      repository = "https://github.com/comame/clock-ese"
    }
    crazybuz = {
      namespace  = "comame-xyz"
      image      = "registry.comame.dev/static-crazybuz"
      repository = "https://github.com/comame/CRAZYBUZ"
    }
    comame-xyz = {
      namespace  = "comame-xyz"
      image      = "registry.comame.dev/static-comame-xyz"
      repository = "https://github.com/comame/comame-xyz"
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
      staticImageReference = "${each.value.image}:latest"
      repository           = each.value.repository
      builds               = "${each.value.image}=/"
    })
  ]
}
