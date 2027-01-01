require 'minitest/autorun'
require 'yaml'

# The stamp step reads its own request with the pipeline's service account. Kratix
# derives that name (<promise>-resource-configure-<pipeline>); a wrong name in the
# RoleBinding means "Forbidden" at runtime, which no offline test would see, so the
# names are read from the Promise files here.
class RequestThreadRbacTest < Minitest::Test
  STAMPED = %w[namespace keyvault storage-account resource-group].freeze
  DOCS = YAML.load_stream(File.read('gitops/infra/kratix/base/configs/workload/request-thread-rbac.yaml'))

  def role
    DOCS.find { |d| d['kind'] == 'Role' }
  end

  def binding
    DOCS.find { |d| d['kind'] == 'RoleBinding' }
  end

  def pipelines(promise)
    doc = YAML.load_file("promises/#{promise}/promise.yaml")
    doc.dig('spec', 'workflows', 'resource', 'configure')
  end

  def test_role_is_get_only_on_named_request_kinds
    role['rules'].each do |rule|
      assert_equal ['get'], rule['verbs']
      refute_includes rule['resources'], '*'
    end
  end

  def test_binding_names_match_the_pipelines_of_the_promise_files
    names = binding['subjects'].map { |s| s['name'] }
    STAMPED.each do |promise|
      pipeline = pipelines(promise).find { |p| p['metadata']['name'].start_with?('configure') }
      assert_includes names, "#{promise}-resource-configure-#{pipeline['metadata']['name']}"
    end
    assert_equal STAMPED.size, names.size
  end

  def test_every_pipeline_with_a_notify_container_runs_the_stamp_stage
    Dir['promises/*/promise.yaml'].each do |file|
      pipes = YAML.load_file(file).dig('spec', 'workflows', 'resource', 'configure') || []
      pipes.flat_map { |p| p['spec']['containers'] }.select { |c| c['name'] == 'notify' }.each do |c|
        stage = c['env'].find { |e| e['name'] == 'NOTIFY_STAGE' }
        assert_equal 'stamp', stage['value'], "#{file}: notify container is not the stamp stage"
        refute c['env'].any? { |e| e['name'] == 'SLACK_WEBHOOK_URL' }, "#{file}: webhook still wired"
      end
    end
  end
end
