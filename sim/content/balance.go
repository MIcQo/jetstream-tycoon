package content

// Balance holds the tunable coefficients of the formulas in TECH_DESIGN §7. All
// money is in cents. Changing a value changes game results, so the content version
// changes with it.
type Balance struct {
	Demand      DemandBalance      `json:"demand"`
	Pricing     PricingBalance     `json:"pricing"`
	Service     ServiceBalance     `json:"service"`
	Reputation  ReputationBalance  `json:"reputation"`
	Flights     FlightBalance      `json:"flights"`
	Aging       AgingBalance       `json:"aging"`
	Fuel        FuelBalance        `json:"fuel"`
	Countries   CountryBalance     `json:"countries"`
	Leases      LeaseBalance       `json:"leases"`
	Finance     FinanceBalance     `json:"finance"`
	Competition CompetitionBalance `json:"competition"`
	Hubs        HubBalance         `json:"hubs"`
	UsedMarket  UsedMarketBalance  `json:"usedMarket"`
	Events      EventBalance       `json:"events"`
	Missions    MissionBalance     `json:"missions"`
}

// MissionBalance: the mission board (VISION: missions and contracts).
type MissionBalance struct {
	Slots       int `json:"slots"`       // missions offered at each refresh
	RefreshDays int `json:"refreshDays"` // unaccepted offers are replaced this often
	MaxActive   int `json:"maxActive"`   // accepted missions at once
}

// EventBalance: how often random events fire (VISION: random events).
type EventBalance struct {
	DailyChance float64 `json:"dailyChance"` // per airline and day, that some eligible event fires
	MaxPending  int     `json:"maxPending"`  // open decisions per airline; no new event while at the cap
	NewsKept    int     `json:"newsKept"`    // news feed length
}

// UsedMarketBalance: the second-hand plane market (VISION: plane aging).
type UsedMarketBalance struct {
	Offers       int     `json:"offers"`      // planes listed at each refresh
	MaxOffers    int     `json:"maxOffers"`   // with planes sold into the market
	RefreshDays  int     `json:"refreshDays"` // the list is replaced this often
	Markup       float64 `json:"markup"`      // asking price = resale value · markup
	AgeMin       float64 `json:"ageMin"`      // of maxAgeDays
	AgeMax       float64 `json:"ageMax"`
	ConditionMin float64 `json:"conditionMin"`
	ConditionMax float64 `json:"conditionMax"`
}

// HubBalance: who may designate a hub and how many (VISION: hubs).
type HubBalance struct {
	MinLevel       int   `json:"minLevel"`       // airport level needed to designate a hub
	MaxHubs        int   `json:"maxHubs"`        // hubs per airline, the home hub included
	DesignateCents int64 `json:"designateCents"` // one-off cost of designating a hub
}

// DemandBalance: D_OD = d0 · popFactor_A · popFactor_B / distFactor · wealthAvg · mods.
type DemandBalance struct {
	D0                 float64 `json:"d0"`
	BusinessShareMin   float64 `json:"businessShareMin"` // share of D going business, by business profile
	BusinessShareMax   float64 `json:"businessShareMax"`
	ConnectFactor      float64 `json:"connectFactor"`      // connecting demand through a hub
	ConnectingDiscount float64 `json:"connectingDiscount"` // fare multiplier for connections
	MediumAirportShare float64 `json:"mediumAirportShare"` // airportSizeFactor for medium airports
}

// PricingBalance: ref_eco = (base + perKm·km) · wealthAvg; ref_biz = bizMultiplier · ref_eco.
type PricingBalance struct {
	RefBaseCents   int64   `json:"refBaseCents"`
	RefPerKmCents  float64 `json:"refPerKmCents"`
	BizMultiplier  float64 `json:"bizMultiplier"`
	ElasticityEco  float64 `json:"elasticityEco"`
	ElasticityBiz  float64 `json:"elasticityBiz"`
	PriceFactorMin float64 `json:"priceFactorMin"`
	PriceFactorMax float64 `json:"priceFactorMax"`
}

// ServiceBalance: 0.7 + 0.3·condition + 0.05·planeLevel + 0.03·airportLevel.
type ServiceBalance struct {
	Base               float64 `json:"base"`
	ConditionWeight    float64 `json:"conditionWeight"`
	PlaneLevelWeight   float64 `json:"planeLevelWeight"`
	AirportLevelWeight float64 `json:"airportLevelWeight"`
	BusinessMultiplier float64 `json:"businessMultiplier"` // business weighs the non-constant part more
}

// ReputationBalance: factor = 0.5 + reputation/100; reputation 0..100.
type ReputationBalance struct {
	Start         float64 `json:"start"`
	DelayPenalty  float64 `json:"delayPenalty"`
	CancelPenalty float64 `json:"cancelPenalty"`
	OnTimeTarget  float64 `json:"onTimeTarget"` // on-time rate above which reputation grows
	GainPerPoint  float64 `json:"gainPerPoint"` // per on-time point above target, per day
	DecayPerDay   float64 `json:"decayPerDay"`  // fraction of the distance to Start recovered daily
}

// FlightBalance: turnaround, delay/cancel split, delayed revenue.
type FlightBalance struct {
	TurnaroundTicks      int     `json:"turnaroundTicks"`
	DelayShareOfFailures float64 `json:"delayShareOfFailures"`
	DelayRevenueFactor   float64 `json:"delayRevenueFactor"`
	ConditionReliability float64 `json:"conditionReliability"` // weight of condition in success chance
	CancelRebookShare    float64 `json:"cancelRebookShare"`
}

// AgingBalance: condition decay, overhaul, depreciation.
type AgingBalance struct {
	ConditionDecayPerHour float64 `json:"conditionDecayPerHour"`
	OverhaulCostShare     float64 `json:"overhaulCostShare"`
	OverhaulDays          int     `json:"overhaulDays"`
	DailyDepreciation     float64 `json:"dailyDepreciation"` // multiplied daily: 0.88^(1/365)
	ReconfigureTicks      int     `json:"reconfigureTicks"`
	ReconfigureCostShare  float64 `json:"reconfigureCostShare"` // of the plane's list price
	OverAgeReliability    float64 `json:"overAgeReliability"`   // reliability factor past maxAgeDays
}

// FuelBalance: p' = p + θ(μ − p) + σ·μ·Z + shock, clamped to [minFactor·μ, maxFactor·μ].
type FuelBalance struct {
	MeanCentsPerUnit int64   `json:"meanCentsPerUnit"`
	Theta            float64 `json:"theta"`
	Sigma            float64 `json:"sigma"`
	ShockChance      float64 `json:"shockChance"`
	ShockMin         float64 `json:"shockMin"`
	ShockMax         float64 `json:"shockMax"`
	ShockDays        int     `json:"shockDays"`
	MinFactor        float64 `json:"minFactor"`
	MaxFactor        float64 `json:"maxFactor"`
}

// CountryBalance: price = k · priceBase; daily upkeep share; start cash.
type CountryBalance struct {
	PriceK            float64 `json:"priceK"`
	UpkeepShare       float64 `json:"upkeepShare"`
	StartCashCents    int64   `json:"startCashCents"`
	StartCashMinCents int64   `json:"startCashMinCents"`
	StartCashMaxCents int64   `json:"startCashMaxCents"`
	StartCashExponent float64 `json:"startCashExponent"`
	OwnerFeeShare     float64 `json:"ownerFeeShare"`
	ActiveServiceDays int     `json:"activeServiceDays"`
}

// LeaseBalance: landing rights.
type LeaseBalance struct {
	UpfrontShareMin     float64 `json:"upfrontShareMin"`
	UpfrontShareMax     float64 `json:"upfrontShareMax"`
	YearlyLeaseShare    float64 `json:"yearlyLeaseShare"`
	LeasedFeeMultiplier float64 `json:"leasedFeeMultiplier"`
}

// FinanceBalance: loans, overdraft, credit tiers, liquidation.
type FinanceBalance struct {
	BaseRate        float64      `json:"baseRate"`
	CreditTiers     []CreditTier `json:"creditTiers"` // ordered by MinScore descending
	OverdraftRate   float64      `json:"overdraftRate"`
	LiquidationDays int          `json:"liquidationDays"`
	Restructurings  int          `json:"restructurings"`
	MaxLoanWeeks    int          `json:"maxLoanWeeks"`
	MinLoanWeeks    int          `json:"minLoanWeeks"`
	MinLoanCents    int64        `json:"minLoanCents"`
	// MaxDebtShare caps loans: total debt after a new loan ≤ MaxDebtShare · gross assets.
	MaxDebtShare float64 `json:"maxDebtShare"`
	// MissedRatePenalty is added to a loan's annual rate for each missed instalment.
	MissedRatePenalty float64 `json:"missedRatePenalty"`
	// DistressDays: an airline is in distress while it missed an instalment this recently.
	DistressDays int `json:"distressDays"`
	// Restructuring terms (TECH_DESIGN §8).
	RestructureRate        float64 `json:"restructureRate"`
	RestructureWeeks       int     `json:"restructureWeeks"`
	RestructureReputation  float64 `json:"restructureReputation"`
	RestructureCreditScore int     `json:"restructureCreditScore"`
	RestructureOfferDays   int     `json:"restructureOfferDays"` // then the offer is taken by default
}

// CreditTier: the spread above BaseRate for a credit score at or above MinScore.
// A tier without loans (NoLoans) is the lowest.
type CreditTier struct {
	MinScore int     `json:"minScore"`
	Spread   float64 `json:"spread"`
	NoLoans  bool    `json:"noLoans,omitempty"`
}

// CompetitionBalance: background carriers.
type CompetitionBalance struct {
	PriceAdjust   float64 `json:"priceAdjust"`
	UndercutShare float64 `json:"undercutShare"` // player share that triggers undercutting
	UndercutDays  int     `json:"undercutDays"`
	UndercutMin   float64 `json:"undercutMin"`
	UndercutMax   float64 `json:"undercutMax"`

	UndercutChance float64 `json:"undercutChance"` // daily chance once the leader has held the market long enough
	PriceNoise     float64 `json:"priceNoise"`     // ± noise on the reference fare the carriers drift toward
	PriceSpread    float64 `json:"priceSpread"`    // ± spread of a new carrier's fares around the reference
	QualityMin     float64 `json:"qualityMin"`
	QualityMax     float64 `json:"qualityMax"`
	SmallMarketPax float64 `json:"smallMarketPax"` // daily demand below which a market has at most 1 carrier
	BigMarketPax   float64 `json:"bigMarketPax"`   // daily demand from which a market has 2–3 carriers
	MinWeight      float64 `json:"minWeight"`      // a carrier never shrinks below this weight
}
