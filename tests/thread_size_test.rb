require 'minitest/autorun'
require 'yaml'

# The Team onboarding composer tells the Slack notifiers how many XRs one thread
# waits for (thread-size = number of children). That only works while each child
# request produces exactly one XR of a kind the workload watcher counts. This
# test guards that assumption; if a Promise starts to write a second XR, or an
# XR the watcher does not count, the check mark would come too early or never.
class ThreadSizeTest < Minitest::Test
  CHILDREN = File.read('promises/team-onboarding/workflows/resource/configure/children.go', encoding: 'UTF-8')
                 .scan(/child\{"([a-z]+requests)"/).flatten.uniq.freeze
  WATCHED = File.read('promises/shared/notify/main.go', encoding: 'UTF-8')
                .scan(/Resource: "(x[a-z]+)"/).flatten.freeze

  # promise directory for a request plural, read from the Promise's own API names
  def promise_dir(plural)
    Dir.glob('promises/*/promise.yaml').find do |f|
      YAML.load_file(f).dig('spec', 'api', 'spec', 'names', 'plural') == plural
    end&.then { |f| File.dirname(f) }
  end

  def test_children_are_the_four_expected_kinds
    assert_equal %w[keyvaultrequests namespacerequests resourcegrouprequests storageaccountrequests],
                 CHILDREN.sort
    assert_equal %w[xkeyvaults xnamespaces xresourcegroups xstorageaccounts], WATCHED.sort
  end

  def test_each_child_writes_exactly_one_counted_xr
    CHILDREN.each do |plural|
      dir = promise_dir(plural)
      refute_nil dir, "no Promise with request plural #{plural}"
      code = Dir.glob("#{dir}/workflows/resource/configure/*.go").reject { |f| f.end_with?('_test.go') }
                .map { |f| File.read(f, encoding: 'UTF-8') }.join("\n")
      xr_files = code.scan(%r{/kratix/output/(x[a-z]+)[-.%"]}).flatten.uniq
      assert_equal 1, xr_files.size, "#{plural}: want exactly one x*.yaml output, got #{xr_files}"
      kinds = code.scan(/"(X[A-Za-z]+)"/).flatten.uniq
      assert_equal 1, kinds.size, "#{plural}: want exactly one XR kind, got #{kinds}"
      assert_includes WATCHED, "#{kinds.first.downcase}s", "#{plural}: #{kinds.first} is not in watchedResources"
    end
  end
end
