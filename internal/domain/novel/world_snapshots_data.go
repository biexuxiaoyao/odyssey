package noveldomain

// loadWorldSnapshots returns the full set of world state snapshots for 中药味,
// derived from WORLD_STATE_SNAPSHOTS.md. These are used as fallback when
// the World Engine is not available.
//
// Each snapshot index corresponds to a chapter boundary:
//   [0]  = story start (pre-ch01)
//   [1]  = after ch01
//   [2]  = after ch02
//   ...up to [16] = after ch23 (all cognitive gaps closed)
func loadWorldSnapshots() []WorldStateSnapshot {
	return []WorldStateSnapshot{
		// ── [0] Story start, pre-ch01 (1999 summer) ──
		{
			Chapter: 0,
			EpistemicState: &EpistemicStateSnapshot{
				Chapter: 0,
				Constraints: []string{
					"宋晚不能表现出知道江辞在等她",
					"江辞不能表现出自己绕路是故意的",
					"禁止全知叙述（多年以后/如果她知道）",
				},
			},
			HealthState: &HealthStateTracker{
				Chapter: 0,
				SongWan: &CharacterHealth{
					Stage: "先心病术后恢复期", Medication: "每日早晚中药（含苦参）",
					Symptoms: []string{"上楼到三楼需停", "不能快跑", "嘴唇发白"},
					EnergyLevel: "reduced",
				},
				JiangCi: &CharacterHealth{
					Stage: "慢性哮喘稳定期", Medication: "每日早晚中药，必要时雾化器",
					Symptoms: []string{"走路偏慢", "偶有喘息"},
					EnergyLevel: "mildly_reduced",
				},
			},
			EconomicState: &EconomicStateTracker{
				Chapter: 0,
				SongWan: &FamilyEconomy{MonthlyIncome: 1500, DebtLevel: "medium", StressLevel: "tight"},
				JiangCi: &FamilyEconomy{MonthlyIncome: 800, DebtLevel: "low", StressLevel: "severe"},
			},
			ScentState: &ScentStateSnapshot{
				Chapter: 0, SongWanLevel: 1.0, JiangCiLevel: 1.0,
				Comparison: "same",
			},
		},
		// ── [1] After ch01 ──
		{
			Chapter: 1,
			EpistemicState: &EpistemicStateSnapshot{
				Chapter: 1,
				Constraints: []string{
					"宋晚不能主动和江辞说话（她以为他讨厌她）",
					"江辞不能解释自己为什么走这条路",
					"两人之间只能发生偶发对话",
				},
			},
			HealthState: &HealthStateTracker{
				Chapter: 1,
				SongWan: &CharacterHealth{
					Stage: "先心病术后恢复期", Medication: "每日早晚中药（含苦参）",
					EnergyLevel: "reduced",
				},
				JiangCi: &CharacterHealth{
					Stage: "慢性哮喘稳定期", Medication: "每日早晚中药",
					EnergyLevel: "mildly_reduced",
				},
			},
			ScentState: &ScentStateSnapshot{
				Chapter: 1, SongWanLevel: 1.0, JiangCiLevel: 1.0,
				Comparison: "same", EventNote: "两股药味在教室同时扩散，前桌反应明显",
			},
		},
		// ── [2] After ch02 ──
		{
			Chapter: 2,
			EpistemicState: &EpistemicStateSnapshot{
				Chapter: 2,
				Constraints: []string{},
			},
			HealthState: &HealthStateTracker{Chapter: 2},
			ScentState: &ScentStateSnapshot{
				Chapter: 2, SongWanLevel: 1.0, JiangCiLevel: 1.0,
				Comparison: "same", EventNote: "保温杯碰在一起——第一次有\"关系信号\"的含义",
			},
		},
		// ── [3] After ch03 ──
		{
			Chapter: 3,
			EpistemicState: &EpistemicStateSnapshot{
				Chapter: 3,
				Constraints: []string{
					"宋晚不能在第4章主动提小学被孤立的事（她知道但不能在对话中使用）",
					"江辞不知道母亲说了这件事，行为不能表现出\"她知道我被孤立过\"",
					"不能在第4章解释砂锅缺口的含义（第23章回收的内容）",
				},
			},
			HealthState: &HealthStateTracker{Chapter: 3},
			ScentState: &ScentStateSnapshot{
				Chapter: 3, SongWanLevel: 1.0, JiangCiLevel: 1.0,
				Comparison: "same", EventNote: "宋晚说\"不觉得难闻\"——江辞听到的最重要的话",
			},
		},
		// ── [4] After ch04 ── 关键：药味第一次变化 ──
		{
			Chapter: 4,
			EpistemicState: &EpistemicStateSnapshot{
				Chapter: 4,
				Constraints: []string{
					"宋晚没注意到药味变了（只换了药方）",
					"江辞闻出了变化但不能直接解释\"我知道你的药方变了\"",
				},
			},
			HealthState: &HealthStateTracker{
				Chapter: 4,
				SongWan: &CharacterHealth{
					Stage: "康复期第一次调整", Medication: "去苦参加麦冬",
					Symptoms: []string{"心脏不适请假一周"},
					EnergyLevel: "reduced",
				},
			},
			ScentState: &ScentStateSnapshot{
				Chapter: 4, SongWanLevel: 0.85, JiangCiLevel: 1.0,
				Comparison: "different", EventNote: "宋晚药味变钝（苦参去除）",
			},
		},
		// ── [5] After ch05 ──
		{
			Chapter: 5,
			HealthState: &HealthStateTracker{
				Chapter: 5,
				SongWan: &CharacterHealth{
					Stage: "持续好转", Medication: "药量继续减少",
					Symptoms: []string{"上楼不再停"},
					EnergyLevel: "normal-ish",
				},
			},
			ScentState: &ScentStateSnapshot{
				Chapter: 5, SongWanLevel: 0.7, JiangCiLevel: 1.0,
				Comparison: "different",
			},
		},
		// ── [6] After ch06 ──
		{
			Chapter: 6,
			EpistemicState: &EpistemicStateSnapshot{
				Chapter: 6,
				Constraints: []string{
					"宋晚不能在高中阶段表现出信是江辞写的",
					"江辞不知道她有没有看到信，行为不能基于\"她应该看过信了\"",
				},
			},
		},
		// ── [7] After ch07 ──
		{
			Chapter: 7,
			HealthState: &HealthStateTracker{
				Chapter: 7,
				JiangCi: &CharacterHealth{
					Stage: "恶化期激素治疗开始", Medication: "中药+吸入激素+口服激素",
					Symptoms: []string{"哮喘加重", "活动后喘息"},
					AppearanceNotes: "满月脸出现",
					EnergyLevel: "reduced",
				},
			},
		},
		// ── [8] After ch08 ── 全书断裂点 ──
		{
			Chapter: 8,
			EpistemicState: &EpistemicStateSnapshot{
				Chapter: 8,
				Constraints: []string{
					"宋晚不能知道江辞关窗和她药味消失之间的关系",
					"江辞不能直接说出\"我退出是因为你好了\"",
					"认知鸿沟在这一章达到最高点——她以为被拒绝，他以为退出被证实",
				},
			},
			HealthState: &HealthStateTracker{
				Chapter: 8,
				SongWan: &CharacterHealth{
					Stage: "康复里程碑", Medication: "继续减量",
					Symptoms: []string{"跑完八百米"},
					EnergyLevel: "normal",
				},
			},
			ScentState: &ScentStateSnapshot{
				Chapter: 8, SongWanLevel: 0, JiangCiLevel: 1.0,
				Comparison: "song_wan_gone", EventNote: "断裂点——她身上彻底没有药味了",
			},
		},
		// ── [9] After ch09 ──
		{Chapter: 9},
		// ── [10] After ch12 (上卷末) ──
		{
			Chapter: 10,
			EpistemicState: &EpistemicStateSnapshot{
				Chapter: 10,
				Constraints: []string{
					"宋晚不知道他来了车站",
					"江辞不知道她回头是在等他",
				},
			},
			EconomicState: &EconomicStateTracker{
				Chapter: 10,
				SongWan: &FamilyEconomy{MonthlyIncome: 2500, DebtLevel: "low", StressLevel: "okay"},
				JiangCi: &FamilyEconomy{MonthlyIncome: 800, DebtLevel: "medium", StressLevel: "severe"},
			},
		},
		// ── [11] After ch17 (中卷中段) ──
		{
			Chapter: 11,
			EpistemicState: &EpistemicStateSnapshot{
				Chapter: 11,
				Constraints: []string{
					"两人不知道对方在同一天走了同一条路",
					"宋晚'想到了他'但只是想到——不能写成'她意识到自己还在想他'",
				},
			},
			HealthState: &HealthStateTracker{
				Chapter: 11,
				SongWan: &CharacterHealth{Stage: "完全康复", Medication: "已停药", EnergyLevel: "normal"},
				JiangCi: &CharacterHealth{
					Stage: "慢性哮喘", Medication: "持续用药",
					Symptoms: []string{"运动耐力持续下降"},
					AppearanceNotes: "浮肿消退但人更瘦了",
					EnergyLevel: "low",
				},
			},
		},
		// ── [12] After ch18 (婚礼) ──
		{
			Chapter: 12,
			EpistemicState: &EpistemicStateSnapshot{
				Chapter: 12,
				Constraints: []string{
					"宋晚不能表现出知道红包是谁给的",
					"江辞不能主动联系她解释红包",
					"苏念北知道真相但不会替他说（等到第24章）",
				},
			},
			EconomicState: &EconomicStateTracker{
				Chapter: 12,
				JiangCi: &FamilyEconomy{MonthlyIncome: 3500, DebtLevel: "low", StressLevel: "okay"},
			},
		},
		// ── [13] After ch19 (药盒) ──
		{
			Chapter: 13,
			EpistemicState: &EpistemicStateSnapshot{
				Chapter: 13,
				Constraints: []string{
					"药盒的秘密不能提前暴露——必须到第24章才打开",
					"江辞不能拆开药盒（到死都没拆）",
					"宋晚不能问他'药收到了吗'",
				},
			},
		},
		// ── [14] After ch21 (中卷末) ──
		{
			Chapter: 14,
			HealthState: &HealthStateTracker{
				Chapter: 14,
				JiangCi: &CharacterHealth{
					Stage: "肺心病晚期", Medication: "已停止喝药",
					Symptoms: []string{"静坐也喘", "不能平躺", "嘴唇甲床发紫"},
					EnergyLevel: "critical",
					AppearanceNotes: "整个人薄得吓人",
				},
			},
		},
		// ── [15] After ch22 (米兰) ── 全书最高点 ──
		{
			Chapter: 15,
			EpistemicState: &EpistemicStateSnapshot{
				Chapter: 15,
				Constraints: []string{
					"宋晚不知道他已经走了",
					"那四个字没发送",
					"禁止心理描写——只有动作",
				},
			},
			ScentState: &ScentStateSnapshot{
				Chapter: 15, SongWanLevel: 0, JiangCiLevel: 0,
				EventNote: "米兰广场上的路人拧开保温杯——她闻到了，他再也听不到了",
			},
		},
		// ── [16] After ch23 (所有认知鸿沟闭合) ──
		{
			Chapter: 16,
			EpistemicState: &EpistemicStateSnapshot{
				Chapter: 16,
				Constraints: []string{
					"所有认知鸿沟已闭合——她知道了一切",
				},
			},
			HealthState: &HealthStateTracker{
				Chapter: 16,
				JiangCi: &CharacterHealth{
					Stage: "已去世", EnergyLevel: "critical",
				},
			},
		},
	}
}
