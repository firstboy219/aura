from aura_worker.agent import checkable_criteria


def test_drops_criteria_about_the_plan_or_absolute_negatives():
    got = checkable_criteria([
        "reports/page.md exists in the workspace.",
        "The plan consists of sequential steps using only allowed tools.",
        "The steps use the tools in order.",
        "No other content is included in the file.",
        "Nothing else is written.",
        "The file contains a one-sentence summary of https://example.com/.",
        "reports/compare.md mentions both IANA and example.com",
        "Only the granted tools are used.",
    ])
    assert got == [
        "reports/page.md exists in the workspace.",
        "The file contains a one-sentence summary of https://example.com/.",
        "reports/compare.md mentions both IANA and example.com",
    ]


def test_keeps_real_output_criteria_and_caps_at_five():
    real = [f"reports/{i}.md lists the planned meetings" for i in range(8)]
    assert checkable_criteria(real) == real[:5]  # "planned" is not "the plan"
    assert checkable_criteria([None, "", 3, "ok file"]) == ["ok file"]


def test_failed_urls():
    from aura_worker.agent import failed_urls
    steps = [
        {"tool_id": "web.fetch", "url": "https://example.com/404", "state": "SKIPPED", "reason": "superseded_by_replan: step_failed"},
        {"tool_id": "web.fetch", "url": "https://www.iana.org/x", "state": "SUCCEEDED"},
        {"tool_id": "web.fetch", "url": "https://a.example/", "state": "FAILED"},
        {"tool_id": "web.fetch", "url": "https://b.example/", "state": "SKIPPED", "reason": "superseded_by_replan"},
        {"tool_id": "workspace.write", "state": "FAILED"},
    ]
    assert failed_urls(steps) == {"https://example.com/404", "https://a.example/"}


def test_drops_criteria_about_asking_the_owner():
    assert checkable_criteria(["No steps ask the owner for confirmation or clarification.",
                               "The task does not ask the owner anything.", "reports/done.md says the job is done"]) == ["reports/done.md says the job is done"]
