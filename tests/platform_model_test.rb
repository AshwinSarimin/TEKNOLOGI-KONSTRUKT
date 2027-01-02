require 'minitest/autorun'
require 'yaml'
require 'json'
require 'open3'
require 'tmpdir'
require 'fileutils'

# Tests for platform-model/model.yaml and scripts/render-model.rb: the rendered
# files follow the model, a broken model is refused, and the files that are not
# generated (enums, labels, catalog groups, plugin config) agree with the model.
class PlatformModelTest < Minitest::Test
  MODEL = YAML.load_file('platform-model/model.yaml')
  UNITS = MODEL.fetch('businessUnits')
  PROMISES = MODEL.fetch('promises')
  GROUPS = YAML.load_stream(File.read('platform-model/organization/groups.yaml')).select { |d| d['kind'] == 'Group' }
  PEOPLE = Dir['platform-model/organization/people/*.yaml'].sort.flat_map { |f| YAML.load_stream(File.read(f)) }

  def render(*args)
    Open3.capture3('ruby', 'scripts/render-model.rb', *args)
  end

  def with_model(mutation)
    Dir.mktmpdir do |dir|
      model = Marshal.load(Marshal.dump(MODEL))
      mutation.call(model)
      path = File.join(dir, 'model.yaml')
      File.write(path, model.to_yaml)
      yield path, dir
    end
  end

  def test_rendered_files_match_the_model
    _out, err, status = render('--check')
    assert status.success?, "rendered files differ from the model:\n#{err}"
  end

  def test_check_names_a_file_that_drifted
    Dir.mktmpdir do |root|
      Dir.glob('{promises,tenants,backstage}/**/*', File::FNM_DOTMATCH).each do |path|
        next unless File.file?(path) && path =~ /rbac\.yaml\z|business-unit-groups\.yaml\z|accessLevels\.generated\.ts\z/

        FileUtils.mkdir_p(File.join(root, File.dirname(path)))
        FileUtils.cp(path, File.join(root, path))
      end
      FileUtils.mkdir_p(File.join(root, 'platform-model'))
      FileUtils.cp('platform-model/model.yaml', File.join(root, 'platform-model/model.yaml'))
      drifted = File.join(root, 'promises/keyvault/rbac.yaml')
      File.write(drifted, File.read(drifted) + "# hand edit\n")
      _out, err, status = render('--check', '--root', root)
      refute status.success?
      assert_includes err, 'promises/keyvault/rbac.yaml'
    end
  end

  def test_each_promise_binds_exactly_its_requesters
    PROMISES.each do |name, promise|
      docs = YAML.load_stream(File.read("promises/#{name}/rbac.yaml"))
      binding = docs.find { |d| d['kind'] == 'RoleBinding' && d['metadata']['name'] == "#{name}-requester" }
      groups = binding['subjects'].select { |s| s['kind'] == 'Group' }.map { |s| s['name'] }.sort
      expected = promise['requesters'].map { |u| "oidc:#{UNITS[u]['groupObjectId']}" }.sort
      assert_equal expected, groups, "#{name}: groups in rbac.yaml differ from requesters"
      role = docs.find { |d| d['kind'] == 'ClusterRole' }
      assert_equal [promise['resource']], role['rules'][0]['resources']
    end
  end

  def test_every_promise_of_the_model_exists_with_the_request_kind_of_the_model
    PROMISES.each do |name, promise|
      manifest = YAML.load_file("promises/#{name}/promise.yaml")
      assert_equal name, manifest.dig('metadata', 'name')
      assert_equal promise['resource'], manifest.dig('spec', 'api', 'spec', 'names', 'plural'), "#{name}: request kind plural"
    end
    listed = YAML.load_file('promises/kustomization.yaml').fetch('resources')
    assert_equal PROMISES.keys.sort, listed.sort, 'promises/kustomization.yaml lists different Promises than the model'
  end

  # Kratix names the service account of a pipeline <promise>-resource-<workflow>-<pipeline name>.
  def test_pipeline_service_accounts_of_the_model_are_the_ones_kratix_derives
    PROMISES.each do |name, promise|
      next unless promise['pipeline']

      manifest = YAML.load_file("promises/#{name}/promise.yaml")
      derived = manifest.dig('spec', 'workflows', 'resource', 'configure').map { |p| "#{name}-resource-configure-#{p.dig('metadata', 'name')}" }
      assert_includes derived, promise['pipeline']['serviceAccount'], "#{name}: pipeline.serviceAccount does not match a pipeline of promise.yaml"
    end
  end

  def test_the_resource_group_helper_is_identical_in_the_pipelines_that_use_it
    # Promises whose pipeline only creates the ResourceGroupRequest use the shared helper;
    # the composer (team-onboarding) has its own children.go.
    kinds = PROMISES.select { |_, p| (p['pipeline'] || {}).fetch('creates', []) == ['resourcegrouprequests'] }.keys
    refute_empty kinds
    files = kinds.map { |k| File.read("promises/#{k}/workflows/resource/configure/resourcegroup.go") }
    assert_equal 1, files.uniq.size, "resourcegroup.go differs between #{kinds.join(' and ')}"
  end

  def test_business_unit_groups_configmap_has_every_unit
    cm = YAML.load_file('gitops/infra/kratix/base/configs/workload/business-unit-groups.yaml')
    expected = UNITS.map { |key, unit| [key, "oidc:#{unit['groupObjectId']}"] }.to_h
    assert_equal expected, cm['data']
  end

  def people_configmap
    YAML.load_file('gitops/infra/kratix/base/configs/workload/platform-people.yaml')
  end

  def test_people_configmap_lists_every_user_and_nothing_else
    cm = people_configmap
    assert_equal 'platform-people', cm['metadata']['name']
    assert_equal 'kratix-workloads', cm['metadata']['namespace']
    assert_equal ['people'], cm['data'].keys
    listed = JSON.parse(cm['data']['people'])
    expected = PEOPLE.select { |d| d['kind'] == 'User' }.map do |user|
      { 'name' => user['metadata']['name'],
        'displayName' => user['spec']['profile']['displayName'],
        'businessUnit' => (user['spec']['memberOf'] & UNITS.keys).first }
    end
    assert_equal expected.sort_by { |p| p['name'] }, listed
    listed.each { |person| assert_equal %w[businessUnit displayName name], person.keys.sort }
  end

  def test_people_configmap_has_no_emails_or_sign_in_annotations
    text = File.read('gitops/infra/kratix/base/configs/workload/platform-people.yaml')
    refute_match(/@|microsoft\.com|github\.com\/user-id/, text)
  end

  def test_headlamp_reader_role_names_exactly_the_two_configmaps
    docs = YAML.load_stream(File.read('gitops/infra/headlamp/base/configs/rbac.yaml'))
    role = docs.find { |d| d['kind'] == 'Role' && d['metadata']['name'] == 'business-unit-groups-reader' }
    assert_equal [%w[business-unit-groups platform-people]], role['rules'].map { |r| r['resourceNames'] }
    assert_equal [['get']], role['rules'].map { |r| r['verbs'] }
  end

  def test_check_names_the_people_file_when_a_person_changes
    Dir.mktmpdir do |root|
      FileUtils.mkdir_p(File.join(root, 'platform-model/organization'))
      FileUtils.cp('platform-model/model.yaml', File.join(root, 'platform-model/model.yaml'))
      FileUtils.cp_r('platform-model/organization/people', File.join(root, 'platform-model/organization/people'))
      _out, err, status = render('--root', root)
      assert status.success?, err
      _out, err, status = render('--check', '--root', root)
      assert status.success?, err
      person = File.join(root, 'platform-model/organization/people/vjera-rundberg.yaml')
      File.write(person, File.read(person).sub('displayName: Vjera Rundberg', 'displayName: V. Rundberg'))
      _out, err, status = render('--check', '--root', root)
      refute status.success?
      assert_includes err, 'platform-people.yaml'
    end
  end

  def test_a_person_without_a_known_business_unit_is_refused
    Dir.mktmpdir do |root|
      FileUtils.mkdir_p(File.join(root, 'platform-model/organization/people'))
      FileUtils.cp('platform-model/model.yaml', File.join(root, 'platform-model/model.yaml'))
      File.write(File.join(root, 'platform-model/organization/people/x.yaml'), <<~YAML)
        apiVersion: backstage.io/v1alpha1
        kind: User
        metadata:
          name: x
        spec:
          profile:
            displayName: X
          memberOf:
            - nowhere
      YAML
      _out, err, status = render('--check', '--root', root)
      assert_equal 1, status.exitstatus
      assert_includes err, 'x'
      assert_includes err, 'business unit'
    end
  end

  def test_headlamp_rbac_views_all_units_and_admin_gets_cluster_admin
    docs = YAML.load_stream(File.read('gitops/infra/headlamp/base/configs/rbac.yaml'))
    admin_key, admin = UNITS.find { |_, u| u['admin'] }
    crb = docs.find { |d| d['kind'] == 'ClusterRoleBinding' && d['roleRef']['name'] == 'cluster-admin' }
    assert_equal ["oidc:#{admin['groupObjectId']}"], crb['subjects'].map { |s| s['name'] }, "cluster-admin only for #{admin_key}"
    viewer = docs.find { |d| d['kind'] == 'ClusterRoleBinding' && d['metadata']['name'] == 'promise-viewer-konstruct-teams' }
    assert_equal UNITS.values.map { |u| "oidc:#{u['groupObjectId']}" }.sort, viewer['subjects'].map { |s| s['name'] }.sort
    kinds = docs.find { |d| d['kind'] == 'ClusterRole' && d['metadata']['name'] == 'promise-request-viewer' }
    assert_equal PROMISES.values.map { |p| p['resource'] }.sort, kinds['rules'][0]['resources']
  end

  def test_admin_business_unit_is_exported_for_the_backstage_backend
    admin_key, = UNITS.find { |_, u| u['admin'] }
    ts = File.read('backstage/app/packages/backend/src/accessLevels.generated.ts')
    assert_includes ts, "export const ADMIN_BUSINESS_UNIT = '#{admin_key}';"
  end

  def test_access_map_lists_the_requesters
    ts = File.read('backstage/app/packages/backend/src/accessLevels.generated.ts')
    PROMISES.each do |name, promise|
      line = ts.lines.find { |l| l =~ /\A  '?#{Regexp.escape(name)}'?:/ }
      refute_nil line, "#{name} missing in accessLevels.generated.ts"
      assert_equal promise['requesters'], line.split(': ', 2).last.scan(/'([a-z-]+)'/).flatten
    end
  end

  def test_pipeline_creates_renders_a_scoped_role
    mutation = lambda do |model|
      model['promises']['keyvault']['pipeline'] = {
        'serviceAccount' => 'keyvault-resource-configure-configure-keyvault',
        'creates' => ['namespacerequests']
      }
    end
    with_model(mutation) do |path, _dir|
      Dir.mktmpdir do |root|
        _out, err, status = render('--model', path, '--root', root)
        assert status.success?, err
        docs = YAML.load_stream(File.read(File.join(root, 'promises/keyvault/rbac.yaml')))
        role = docs.find { |d| d['kind'] == 'Role' }
        assert_equal 'kratix-workloads', role['metadata']['namespace']
        assert_equal ['namespacerequests'], role['rules'][0]['resources']
        assert_equal %w[create get list], role['rules'][0]['verbs']
        bound = docs.find { |d| d['kind'] == 'RoleBinding' && d['metadata']['name'] == 'keyvault-pipeline-creates' }
        assert_equal 'keyvault-resource-configure-configure-keyvault', bound['subjects'][0]['name']
      end
    end
  end

  def test_model_errors_are_refused_with_the_name
    cases = {
      'unknown requester' => [->(m) { m['promises']['keyvault']['requesters'] << 'commerce' }, 'commerce'],
      'no admin' => [->(m) { m['businessUnits']['platform'].delete('admin') }, 'admin'],
      'duplicate group id' => [->(m) { m['businessUnits']['product']['groupObjectId'] = m['businessUnits']['platform']['groupObjectId'] }, 'share'],
      'bad uuid' => [->(m) { m['businessUnits']['product']['groupObjectId'] = 'not-a-uuid' }, 'UUID'],
      'empty requesters' => [->(m) { m['promises']['namespace']['requesters'] = [] }, 'requesters']
    }
    cases.each do |label, (mutation, expected)|
      with_model(mutation) do |path, dir|
        _out, err, status = render('--check', '--model', path, '--root', dir)
        refute status.success?, "#{label}: expected the model to be refused"
        assert_includes err, expected, label
      end
    end
  end

  def test_missing_or_broken_input_is_a_clean_error
    _out, err, status = render('--check', '--model', '/nonexistent/model.yaml')
    assert_equal 1, status.exitstatus
    assert_includes err, 'cannot read the model'
    refute_includes err, 'from '
    _out, err, status = render('--check', '--root')
    assert_equal 1, status.exitstatus
    assert_includes err, '--root needs a value'
    Dir.mktmpdir do |dir|
      path = File.join(dir, 'model.yaml')
      File.write(path, "businessUnits: [unclosed\n")
      _out, err, status = render('--check', '--model', path)
      assert_equal 1, status.exitstatus
      assert_includes err, 'cannot read the model'
    end
    with_model(->(m) { m['businessUnits']['product'] = 'not a mapping' }) do |path, dir|
      _out, err, status = render('--check', '--model', path, '--root', dir)
      assert_equal 1, status.exitstatus
      assert_includes err, 'must be a mapping'
      refute_includes err, 'NoMethodError'
    end
  end

  # -- the files that are not generated agree with the model ------------------

  def test_team_onboarding_business_unit_enum_equals_the_model
    promise = YAML.load_file('promises/team-onboarding/promise.yaml')
    enum = promise.dig('spec', 'api', 'spec', 'versions', 0, 'schema', 'openAPIV3Schema', 'properties', 'spec', 'properties', 'businessUnit', 'enum')
    assert_equal UNITS.keys.sort, enum.sort, 'promises/team-onboarding/promise.yaml: businessUnit enum differs from the business units of the model'
  end

  def test_backstage_template_business_unit_enums_are_business_units
    Dir.glob('backstage/templates/*.yaml').each do |path|
      template = YAML.load_file(path)
      Array(template.dig('spec', 'parameters')).each do |page|
        enum = page.dig('properties', 'businessUnit', 'enum')
        next unless enum

        assert_empty enum - UNITS.keys, "#{path}: businessUnit enum has a value that is not a business unit"
      end
    end
  end

  def test_templates_carry_the_access_label_of_their_promise
    published = YAML.load_file('gitops/infra/backstage/base/controllers/helm-values.yaml')
                    .dig('backstage', 'appConfig', 'catalog', 'locations').map { |l| l['target'].to_s.split('/').last }
    by_template = {
      'namespace-request.yaml' => 'namespace',
      'keyvault-request.yaml' => 'keyvault',
      'storage-account-request.yaml' => 'storage-account',
      'resource-group-request.yaml' => 'resource-group',
      'onboarding-wizard.yaml' => 'team-onboarding'
    }
    by_template.each do |file, promise|
      assert_includes published, file, "#{file} is not published in helm-values.yaml"
      assert PROMISES.key?(promise)
      template = YAML.load_file("backstage/templates/#{file}")
      assert_equal promise, template.dig('metadata', 'labels', 'teknologi.io/access'), "#{file}: access label"
    end
  end

  def test_every_business_unit_has_a_backstage_group
    names = GROUPS.map { |d| d['metadata']['name'] }
    assert_empty UNITS.keys - names, 'business units without a Backstage Group entity'
  end

  def test_every_user_belongs_to_a_group
    group_names = GROUPS.map { |d| d['metadata']['name'] }
    PEOPLE.each do |user|
      refute_empty user.dig('spec', 'memberOf').to_a, "#{user['metadata']['name']} has no memberOf"
      assert_empty user.dig('spec', 'memberOf').to_a - group_names, "#{user['metadata']['name']} is a member of an unknown group"
    end
  end

  def test_membership_is_written_once_in_the_person_file
    GROUPS.each do |group|
      refute group['spec'].key?('members'), "#{group['metadata']['name']}: remove spec.members, membership is memberOf in the person file"
    end
  end

  def test_entity_names_are_unique
    names = (GROUPS + PEOPLE).map { |d| [d['kind'], d['metadata']['name']] }
    assert_equal names.uniq, names
  end

  # Team files are opened as a PR by the team-onboarding Promise:
  # platform-model/organization/teams/<businessUnit>/<appName>.yaml, one Group,
  # members written as user:default/<name>. The folder may be empty.
  def team_problems(file, docs, unit_names, user_names)
    return ["#{file}: one Group per file"] unless docs.size == 1 && docs.first['kind'] == 'Group'

    group = docs.first
    parts = file.split('/')
    problems = []
    problems << "#{file}: file name is not the team name" unless File.basename(file, '.yaml') == group['metadata']['name']
    problems << "#{file}: parent is not a business-unit Group" unless unit_names.include?(group.dig('spec', 'parent'))
    problems << "#{file}: folder #{parts[-2]} is not the parent" unless parts[-2] == group.dig('spec', 'parent')
    group.dig('spec', 'members').to_a.each do |member|
      name = member.sub(%r{\Auser:default/}, '')
      problems << "#{file}: member #{member} is not a User" unless user_names.include?(name)
    end
    problems
  end

  def test_team_files_are_valid_groups_of_known_people
    units = GROUPS.map { |d| d['metadata']['name'] }
    users = PEOPLE.map { |d| d['metadata']['name'] }
    Dir['platform-model/organization/teams/*/*.yaml'].sort.each do |file|
      assert_empty team_problems(file, YAML.load_stream(File.read(file)), units, users)
    end
  end

  def test_team_check_names_a_bad_team_file
    units = %w[platform product]
    users = %w[ashwin-sarimin]
    good = [{ 'kind' => 'Group', 'metadata' => { 'name' => 'kriza' }, 'spec' => { 'parent' => 'platform', 'members' => ['user:default/ashwin-sarimin'] } }]
    assert_empty team_problems('platform-model/organization/teams/platform/kriza.yaml', good, units, users)

    bad = [{ 'kind' => 'Group', 'metadata' => { 'name' => 'kriza' }, 'spec' => { 'parent' => 'nowhere', 'members' => ['user:default/nobody'] } }]
    problems = team_problems('platform-model/organization/teams/platform/kriza.yaml', bad, units, users)
    assert_includes problems.join("\n"), 'parent is not a business-unit Group'
    assert_includes problems.join("\n"), 'member user:default/nobody is not a User'
  end

  def test_every_person_file_is_named_after_its_user
    Dir['platform-model/organization/people/*.yaml'].each do |file|
      docs = YAML.load_stream(File.read(file))
      assert_equal 1, docs.size, "#{file}: one User per file"
      assert_equal 'User', docs.first['kind'], "#{file}: kind"
      assert_equal File.basename(file, '.yaml'), docs.first['metadata']['name'], "#{file}: file name"
    end
  end

  def test_headlamp_plugin_admin_business_unit_is_the_model_admin
    config = File.read('headlamp/plugins/kratix-console/src/platform.config.ts')
    admin_key = UNITS.find { |_, u| u['admin'] }.first
    assert_match(/adminBusinessUnit: '#{admin_key}'/, config)
  end
end
