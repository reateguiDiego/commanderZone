import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

spec = importlib.util.spec_from_file_location('monitor', Path(__file__).with_name('capacity-monitor.py'))
monitor = importlib.util.module_from_spec(spec)
spec.loader.exec_module(monitor)


class CapacityTest(unittest.TestCase):
    def test_sustained_levels(self):
        for users, level in [(69, 0), (70, 1), (85, 2), (100, 3)]:
            self.assertEqual(monitor.evaluate([{'web_recent_users': users}]*5, False)[0], level)

    def test_spike_and_missing_samples(self):
        self.assertEqual(monitor.evaluate([{'cpu_percent': 95}]*4, False)[0], 0)
        self.assertEqual(monitor.evaluate([{'cpu_percent': 95}]*4 + [{'cpu_percent': None}], False)[0], 0)

    def test_runtime_queue_utilization(self):
        for utilization, level in [(69, 0), (70, 1), (85, 2), (95, 3)]:
            self.assertEqual(monitor.evaluate([{'runtime_queue_utilization_percent': utilization}]*5, False)[0], level)

    def test_queue_saturation_is_immediate(self):
        self.assertEqual(monitor.evaluate([], True)[0], 3)

    def test_public_status_contains_only_timestamp_and_level(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / 'public' / 'status.json'
            monitor.publish_status(path, 123, 3)
            monitor.publish_status(path, 124, 0)
            self.assertEqual(json.loads(path.read_text()), {'timestamp': 124, 'level': 0})


if __name__ == '__main__':
    unittest.main()
