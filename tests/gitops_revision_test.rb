require 'minitest/autorun'
require 'yaml'

# Everything that follows a branch of this repository follows the same one: the FluxInstance
# of each cluster and the branch team onboarding opens its pull requests against. That is the
# rebuild branch while it is tested, and main after the merge.
class GitopsRevisionTest < Minitest::Test
  ROOT = File.expand_path('..', __dir__)
  REPO = 'https://github.com/AshwinSarimin/TEKNOLOGI-KONSTRUKT.git'
  ALLOWED = %w[main plan/rebuild-with-flux].freeze

  def flux_branches
    %w[hub workload].map do |cluster|
      sync = YAML.load_file(File.join(ROOT, "gitops/fleet/clusters/#{cluster}/flux-system/flux-instance.yaml")).dig('spec', 'sync')
      assert_equal REPO, sync['url'], cluster
      sync['ref'].delete_prefix('refs/heads/')
    end
  end

  def onboarding_branch
    YAML.load_file(File.join(ROOT, 'gitops/infra/kratix/base/configs/workload/platform-config.yaml')).dig('data', 'organizationBaseBranch')
  end

  def test_one_branch_everywhere
    branches = (flux_branches + [onboarding_branch]).uniq
    assert_equal 1, branches.length, "different branches: #{branches}"
    assert_includes ALLOWED, branches.first
  end
end
