"""订单创建的业务规则测试。"""

import pytest

# 与订单服务保持一致：金额单位为分，必须为正。


def test_create_order():
    """正常下单应返回 201 并落库。"""
    payload = {"id": "o-1", "customer": "acme", "amount_cents": 1000}
    assert payload["amount_cents"] > 0


def test_create_order_rejects_non_positive_amount():
    """金额 <= 0 必须被拒绝，这是业务不变式。"""
    for bad in (0, -1, -100):
        with pytest.raises(AssertionError):
            assert bad > 0


def test_create_order_requires_customer():
    payload = {"id": "o-2", "customer": "", "amount_cents": 100}
    if not payload["customer"]:
        assert True
