require 'minitest/autorun'
require 'yaml'

# The workload-watcher is the only watcher on the workload cluster: the old
# notify-watcher and its webhook are gone (both would post "live" for one XR).
# Its rights are the four XR kinds it counts, no wildcard.
class WorkloadWatcherTest < Minitest::Test
  NEW = 'gitops/infra/workload-watcher/base/configs'.freeze
  WATCHED = File.read('promises/shared/notify/main.go', encoding: 'UTF-8')
                .scan(/Resource: "(x[a-z]+)"/).flatten.freeze

  def docs(dir)
    Dir.glob("#{dir}/*.yaml").reject { |f| File.basename(f) == 'kustomization.yaml' }
       .flat_map { |f| YAML.load_stream(File.read(f, encoding: 'UTF-8')) }.compact
  end

  def ids(list)
    list.map { |d| [d['kind'], d.dig('metadata', 'namespace'), d.dig('metadata', 'name')] }
  end

  def test_every_name_starts_with_workload_watcher
    # The namespace kratix-workloads is shared; everything in it is the watcher's own.
    ids(docs(NEW)).reject { |kind, _, _| kind == 'Namespace' }.each { |_, _, name| assert_match(/\Aworkload-watcher/, name) }
  end

  def test_clusterrole_is_the_four_xr_kinds_without_wildcards
    role = docs(NEW).find { |d| d['kind'] == 'ClusterRole' }
    xr = role['rules'].find { |r| r['apiGroups'] == ['platform.teknologi.io'] }
    assert_equal WATCHED.sort, xr['resources'].sort
    assert_equal %w[get list patch watch], xr['verbs'].sort
    role['rules'].each do |rule|
      %w[apiGroups resources verbs].each { |f| refute_includes rule[f], '*', "wildcard in #{f}" }
    end
  end

  def test_deployment_uses_only_objects_of_its_own
    dep = docs(NEW).find { |d| d['kind'] == 'Deployment' }
    names = ids(docs(NEW)).map(&:last)
    pod = dep.dig('spec', 'template', 'spec')
    assert_includes names, pod['serviceAccountName']
    pod['imagePullSecrets'].each { |s| assert_includes names, s['name'] }
    env = pod['containers'].first['env']
    refute(env.any? { |e| e['name'] =~ /WEBHOOK/ }, 'the workload-watcher has no webhook')
    assert_equal 'workload', env.find { |e| e['name'] == 'NOTIFY_MODE' }['value']
    token = env.find { |e| e['name'] == 'SLACK_BOT_TOKEN' }.dig('valueFrom', 'secretKeyRef')
    assert_includes names, token['name']
    assert_equal 'token', token['key']
    chan = env.find { |e| e['name'] == 'SLACK_CHANNEL_REQUESTS' }.dig('valueFrom', 'configMapKeyRef')
    assert_includes names, chan['name']
  end

  def test_old_watcher_is_gone
    assert_empty Dir.glob('gitops/infra/notify-watcher/**/*.yaml'), 'notify-watcher manifests are back'
    %w[hub workload].each do |cluster|
      refute_includes tenants(cluster), 'notify-watcher', "notify-watcher is a tenant of #{cluster}"
    end
  end

  def test_component_is_a_tenant_of_the_workload_cluster_only
    assert_includes tenants('workload'), 'workload-watcher'
    refute_includes tenants('hub'), 'workload-watcher'
    assert File.exist?('gitops/infra/workload-watcher/overlays/workload/configs/kustomization.yaml')
  end

  private

  def tenants(cluster)
    YAML.load_file("gitops/fleet/clusters/#{cluster}/cluster-infra-rsp.yaml")
        .dig('spec', 'defaultValues', 'tenants').map { |t| t['name'] }
  end
end
