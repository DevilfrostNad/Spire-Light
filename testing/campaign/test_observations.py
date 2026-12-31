import unittest

from check_observations import anchor, items
from test_round_check import FINISH, trace


def samples():
    for line in trace():
        if line.startswith("spire-qa step"):
            stamp = line.split()[2]
            yield f"spire-observe queue {stamp} actor=0 row=1 target=9 item=1234 flags=0"
            line = line.replace("Some((1,", "Some((4,")
        if line.startswith("spire-qa stuck"):
            yield "spire-observe dispatch ms=5920 actor=0 kind=1 target=0 item=1234 status=0"
            yield "spire-observe cancel ms=5936 actor=0 kind=3 target=0 item=12 cc=1"
            yield "spire-observe dispatch ms=5960 actor=0 kind=2 target=0 item=8 status=-7"
        yield line


class ObserveTest(unittest.TestCase):
    def test_entries_without_actor_ids(self):
        one = "spire-observe anchor ms=512 actor=7865 party=false driven=false"
        two = "spire-observe anchor ms=800 actor=99 party=true driven=false"
        three = "spire-observe anchor ms=1600 actor=0 party=true driven=true"
        self.assertEqual(anchor([one, two, two.replace("800", "896"), three, FINISH]),
                         dict(entries=4, distinct=3, by_role=dict(driven=1, party=2, outside=1)))
        for broken in ([FINISH], [one], [two, one, FINISH], [one, FINISH, two],
                       [one, FINISH, FINISH], [one.replace("512", "509"), FINISH]):
            with self.assertRaises(ValueError):
                anchor(broken)

    def test_queue_is_not_dispatch(self):
        event, = items(list(samples()))
        self.assertEqual(event["item_front"], 11)
        self.assertEqual(event["items"], dict(queue=dict(medpac=11), dispatch=dict(medpac=1),
                                              cancel=dict(shield=1), rejected=dict(stim=1)))

    def test_slot_flags_are_independent(self):
        for value, script, inventory in ((0, 0, 0), (1, 0, 0), (2, 11, 0), (4, 0, 11), (6, 11, 11)):
            event, = items([line.replace("flags=0", f"flags={value}") for line in samples()])
            self.assertEqual(event["queue_flags"], dict(script=script, inventory=inventory))
            self.assertEqual(event["items"]["dispatch"], dict(medpac=1))

    def test_consistent_queue_sampling(self):
        rows = list(samples())
        for broken in (trace(), rows[1:], [rows[0], *rows], rows[:-1]):
            with self.assertRaises(ValueError):
                items(broken)
        for old, new in (("actor=0", "actor=1"), ("target=9", "target=1"), ("row=1", "row=30"),
                         ("ms=512", "ms=520"), ("row=1", "row=?"), ("flags=0", "flags=256")):
            with self.assertRaises(ValueError):
                items([rows[0].replace(old, new), *rows[1:]])


if __name__ == "__main__":
    unittest.main()
