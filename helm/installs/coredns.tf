resource "helm_release" "coredns" {
  name             = "coredns"
  repository       = "https://coredns.github.io/helm"
  chart            = "coredns"
  namespace        = "coredns"
  create_namespace = true

  values = [
    yamlencode({
      isClusterService = false # IMPORTANT: クラスタ内DNSを置き換える目的ではない

      replicaCount = 1

      serviceType = "ClusterIP"
      service = {
        type      = "ClusterIP"
        clusterIP = "None"
        name      = "coredns-ignore"
      }

      deployment = {
        skipConfig = true
      }
    })
  ]
}
