from aura_worker.agent import cascade


class FakeCh:
    def __init__(self, same):
        self.same, self.tiers = same, []

    def call(self, method, params):
        assert method == "llm.complete"
        self.tiers.append(params["tier"])
        return {"structured": {"criteria": [{"met": False}]}, "next_tier_same": self.same}


def never_ok(_):
    return False


def test_no_second_opinion_from_the_same_model():
    ch = FakeCh(same=True)
    cascade(ch, "", "sys", "user", {"type": "object"}, 100, never_ok, purpose="verify")
    assert ch.tiers == ["fast"]


def test_escalates_when_the_next_tier_is_another_model():
    ch = FakeCh(same=False)
    cascade(ch, "", "sys", "user", {"type": "object"}, 100, never_ok, purpose="verify")
    assert ch.tiers == ["fast", "standard"]
