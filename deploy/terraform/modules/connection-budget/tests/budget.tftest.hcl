# Run with `terraform test` in this directory. Nothing is created and no
# provider is needed. That a problem fails the plan is tested where it is
# made to: modules/environment/tests.

variables {
  max_connections      = 800
  reserved_connections = 10
  api_max_tasks        = 12
  worker_tasks         = 2
  db_max_conns         = 14
  db_browse_conns      = 6
  db_worker_conns      = 10
}

run "production_sizes_fit" {
  command = plan

  # 24 x 20 + 4 x 10
  assert {
    condition     = output.peak == 520
    error_message = "the peak is counted wrongly"
  }

  assert {
    condition     = length(output.problems) == 0
    error_message = "a budget that fits was reported as a problem"
  }

  assert {
    condition     = output.usable == 790
    error_message = "the usable connections are counted wrongly"
  }
}

run "scaling_past_the_server_is_a_problem" {
  command = plan

  variables {
    api_max_tasks = 20
  }

  # 40 x 20 + 4 x 10 = 840 > 790
  assert {
    condition     = length(output.problems) == 1 && strcontains(output.problems[0], "840 connections")
    error_message = "840 connections wanted of 790 usable was not reported"
  }
}

run "exactly_full_is_allowed" {
  command = plan

  variables {
    max_connections      = 100
    reserved_connections = 10
    api_max_tasks        = 2
    worker_tasks         = 1
    # 4 x 20 + 2 x 5 = 90
    db_worker_conns = 5
  }

  assert {
    condition     = output.peak == 90 && length(output.problems) == 0
    error_message = "90 connections of 90 usable must fit"
  }
}

run "one_connection_over_is_a_problem" {
  command = plan

  variables {
    max_connections      = 99
    reserved_connections = 10
    api_max_tasks        = 2
    worker_tasks         = 1
    db_worker_conns      = 5
  }

  assert {
    condition     = length(output.problems) == 1
    error_message = "90 connections of 89 usable must not fit"
  }
}

run "a_process_wanting_more_than_half_is_a_problem" {
  command = plan

  variables {
    max_connections      = 80
    reserved_connections = 10
    api_max_tasks        = 1
    worker_tasks         = 0
    # One task wants 40 of 70 usable. The total fits only without a release
    # in progress; the process would refuse to start either way.
    db_max_conns               = 30
    db_browse_conns            = 10
    deployment_maximum_percent = 100
  }

  assert {
    condition     = length(output.problems) == 1 && strcontains(output.problems[0], "more than half")
    error_message = "a process wanting 40 of 70 usable was not reported"
  }
}

run "no_surge_when_releases_replace_in_place" {
  command = plan

  variables {
    deployment_maximum_percent = 100
  }

  # 12 x 20 + 2 x 10
  assert {
    condition     = output.peak == 260
    error_message = "the peak without a surge is counted wrongly"
  }
}
