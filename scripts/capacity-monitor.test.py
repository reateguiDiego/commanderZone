import importlib.util
import io
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location('monitor', Path(__file__).with_name('capacity-monitor.py'))
monitor = importlib.util.module_from_spec(spec)
spec.loader.exec_module(monitor)


class CapacityTest(unittest.TestCase):
    def test_combined_demand_is_preventive_only(self):
        for users, games, level in [(99, 25, 0), (200, 9, 0), (100, 10, 1), (200, 25, 1)]:
            sample = {'web_recent_users': users, 'active_games': games}
            self.assertEqual(monitor.evaluate([sample]*5, False)[0], level)
        self.assertEqual(monitor.evaluate([sample]*4 + [{'active_games': 10}], False)[0], 0)
        self.assertEqual(monitor.evaluate([{**sample, 'api_pool_utilization_percent': 85}]*5, False)[0], 2)

    def test_pool_cancellation_baseline_hold_and_recovery(self):
        with tempfile.TemporaryDirectory() as directory:
            state = Path(directory) / 'state.json'
            status = Path(directory) / 'status.json'
            env = {'CZ_CAPACITY_STATE': str(state), 'CZ_CAPACITY_STATUS': str(status)}
            with patch.dict(monitor.os.environ, env), patch.object(monitor, 'read_cpu', return_value=[1, 0]), \
                    patch.object(monitor, 'command', return_value='{"web_recent_users":0,"active_games":0}'), \
                    patch.object(monitor.time, 'time') as clock, patch.object(monitor.urllib.request, 'urlopen') as fetch, \
                    patch('builtins.print'):
                for now, count, level in [(100, 48, 0), (160, 49, 3), (220, 49, 3), (460, 0, 3), (520, 0, 0), (580, 1, 3)]:
                    clock.return_value = now
                    fetch.side_effect = [
                        io.BytesIO(json.dumps({'database': {'acquired': 0, 'max': 12, 'canceledAcquireCount': count}}).encode()),
                        io.BytesIO(b'{"actors":[]}'),
                    ]
                    monitor.main()
                    self.assertEqual(json.loads(status.read_text())['level'], level)

    def test_spike_and_missing_samples(self):
        self.assertEqual(monitor.evaluate([{'cpu_percent': 95}]*4, False)[0], 0)
        self.assertEqual(monitor.evaluate([{'cpu_percent': 95}]*4 + [{'cpu_percent': None}], False)[0], 0)

    def test_pool_utilization_levels(self):
        for utilization, level in [(69, 0), (70, 1), (85, 2), (95, 3)]:
            history = [{'api_pool_utilization_percent': utilization}] * 5
            self.assertEqual(monitor.evaluate(history, False)[0], level)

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
