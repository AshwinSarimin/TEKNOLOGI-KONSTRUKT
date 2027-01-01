require 'minitest/autorun'
require 'yaml'

# The hub-watcher gets a namespaced Role on named kinds only: no ClusterRole,
# no wildcard, and write access (patch) only on the six request kinds.
class HubWatcherRbacTest < Minitest::Test
  DOCS = YAML.load_stream(File.read('gitops/infra/hub-watcher/base/configs/rbac.yaml'))
  REQUESTS = %w[namespacerequests keyvaultrequests storageaccountrequests
                storageaccountterraformrequests resourcegrouprequests teamonboardingrequests].freeze

  def role
    DOCS.find { |d| d['kind'] == 'Role' }
  end

  def test_only_namespaced_objects
    kinds = DOCS.map { |d| d['kind'] }
    assert_equal %w[Role RoleBinding ServiceAccount], kinds.sort
    assert_equal 'kratix-workloads', role.dig('metadata', 'namespace')
  end

  def test_no_wildcards
    role['rules'].each do |rule|
      %w[apiGroups resources verbs].each do |field|
        refute_includes rule[field], '*', "wildcard in #{field}: #{rule}"
      end
    end
  end

  def test_patch_only_on_the_request_kinds
    patching = role['rules'].select { |r| r['verbs'].include?('patch') }
    assert_equal 1, patching.size
    assert_equal ['marketplace.kratix.io'], patching.first['apiGroups']
    assert_equal REQUESTS.sort, patching.first['resources'].sort
  end

  def test_jobs_and_pods_are_read_only
    role['rules'].reject { |r| r['apiGroups'] == ['marketplace.kratix.io'] }.each do |rule|
      assert_empty rule['verbs'] - %w[get list watch], "write verb on #{rule['resources']}"
    end
  end

  def test_request_kinds_match_the_watcher_code
    code = File.read('promises/shared/notify/hub.go')
    REQUESTS.each { |plural| assert_includes code, %("#{plural}"), "#{plural} missing in hub.go" }
  end
end
